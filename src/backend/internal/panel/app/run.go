package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"path/filepath"
	"sync"
	"time"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/auth"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/config"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/servers/remote"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/servers/watcher"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/storage/postgres"
	agenttransport "github.com/bearbine/EasyGround/src/backend/internal/panel/transport/agent"
	httptransport "github.com/bearbine/EasyGround/src/backend/internal/panel/transport/http"
)

//===============================
//запускаем сервер. работаем до ошибки или отмены
func Run(ctx context.Context, addr,agentAddr string,cfg config.Config, logger *slog.Logger) error {
	if err := errors.Join(checkAddr(addr),checkAddr(agentAddr)); err != nil{return err}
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
	hub := remote.NewHub()
	serverWatcher := watcher.New(serverStore,hub.Runner,logger)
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
		Runner:hub.Runner,
		Closing:ctx,
				
	}) // передаем зависимости обработчикам и собираем сервер
	
	doors := []*http.Server{
		newServer(addr,handler),//клиенты
		newServer(agentAddr,agenttransport.NewHandler(hub,hostStore,ctx,logger)),
	}
	serverErr := make(chan error,len(doors))
	for _,door := range doors{
		go func(){serverErr <- door.ListenAndServe()}()
		defer func(){_ = door.Close()}()
	}
	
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
	var failed error
	for _,door := range doors{failed = errors.Join(failed,door.Shutdown(shutdownCtx))}
	if failed != nil{return fmt.Errorf("остановка HTTP: %w",failed)}

	return nil
}