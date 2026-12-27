package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"
	"log/slog"
	"sync"
	"path/filepath"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/config"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/storage/postgres"
	httptransport "github.com/bearbine/EasyGround/src/backend/internal/panel/transport/http"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/auth"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/servers"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/servers/fake"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/servers/watcher"
)
//===============================
//запускаем сервер. работаем до ошибки или отмены
func Run(ctx context.Context, addr string,cfg config.Config, logger *slog.Logger) error {
	if err := checkAddr(addr); err != nil{return err}
	//ключ нужен до подключение
	//без него ниче в аудите не будет
	auditKey,err := openAuditKey(ctx,cfg)
	if err != nil{return err}
	//создаем пул и проверяем соединение до запуска сервера
	pool, err := postgres.Open(ctx, cfg.DatabaseURL,auditKey)
	if err !=nil{return err}
	defer pool.Close()
	logger.Info("Подключение к PostgreSQL УСТАНОВЛЕНО")
	
	hostStore := postgres.NewHostStore(pool) //хранилище юзает открытый общий пул
	userStore := postgres.NewUserStore(pool)
	loginChecker,err := auth.NewLoginChecker(userStore)
	auditStore := postgres.NewAuditStore(pool)

	if err != nil{return fmt.Errorf("проверка входа: %w",err)}

	sessionStore := postgres.NewSessionStore(pool)
	tasksCtx,stopTasks := context.WithCancel(ctx)
	var tasks sync.WaitGroup
	defer func(){
		stopTasks()
		tasks.Wait()
	}()
	tasks.Go(func(){cleanSessions(tasksCtx,sessionStore,logger)})
	checkpoint := filepath.Join(filepath.Dir(cfg.AuditKeyFile),"audit.checkpoint")
	tasks.Go(func(){guardAudit(tasksCtx,auditStore,checkpoint,logger)})
	serverStore := postgres.NewServerStore(pool)
	fakeRunner := fake.New()
	runner := func(string) servers.Runner{return fakeRunner}
	serverWatcher := watcher.New(serverStore,runner,logger)
	tasks.Go(func(){serverWatcher.Run(tasksCtx)})

	handler := httptransport.NewHandler(httptransport.Deps{
		Logger:logger,
		Hosts:hostStore,
		LoginChecker:loginChecker,
		LoginJournal:auditStore,
		Sessions:sessionStore,
		Users:userStore,
		Breaches:auth.NewBreachChecker(),
		Audit:auditStore,
		URL:"http://"+addr,
		Servers:serverStore,
		Watcher:serverWatcher,
		Runner:runner,
		Closing:ctx,
				
	}) // передаем зависимости обработчикам и собираем сервер
	server := newServer(addr,handler)

	//канал дает нам результат
	//в то время буфер дает отправить результат без простоя
	serverErr := make(chan error,1)

	//запустим сервак что бы следить за сигналом
	go func() {
		serverErr <- server.ListenAndServe()
	}()
	
	//смотрим ошибку или запрос 
	select{
	case err := <-serverErr:
		if errors.Is(err, http.ErrServerClosed) {return nil}
		return fmt.Errorf("запуск HTTP: %w",err)

	case <-ctx.Done():
		//переходим к норм запросу
	}

	// отдельный срок запроса где исходный ктх отменен
	shutdownCtx, cancel := context.WithTimeout(
		context.Background(),
		5*time.Second,
	)
	defer cancel()

	//стопим соединение и ждем запросы
	if err := server.Shutdown(shutdownCtx); err != nil {
		//если время вышло, то закрываем
		_ = server.Close()
		return fmt.Errorf("остановка HTTP: %w", err)
	}

	return nil 
}