package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/bearbine/EasyGround/src/backend/internal/keeper"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/auth"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/config"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/servers/remote"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/servers/watcher"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/storage/postgres"
	agenttransport "github.com/bearbine/EasyGround/src/backend/internal/panel/transport/agent"
	httptransport "github.com/bearbine/EasyGround/src/backend/internal/panel/transport/http"
	"github.com/bearbine/EasyGround/src/backend/internal/socket"
)

//===============================
//запускаем сервер. работаем до ошибки или отмены
func Run(ctx context.Context, addr string,cfg config.Config, logger *slog.Logger) error {
	if err := checkAddr(addr); err != nil{return err}
	//ключа у панели нет
	//аудит подписывает кипер
	signer := keeper.NewClient(cfg.KeeperSocket,os.Getuid())
	//создаем пул и проверяем соединение до запуска сервера
	pool, err := postgres.Open(ctx, cfg.DatabaseURL,signer)	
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
	tasks.Go(func(){guardAudit(tasksCtx,auditStore,cfg.AuditCheckpoint,logger)})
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
		Passwords:signer,
		Audit:auditStore,
		URL:"http://"+addr,
		Servers:serverStore,
		Watcher:serverWatcher,
		Runner:hub.Runner,
		Closing:ctx,
				
	}) // передаем зависимости обработчикам и собираем сервер
	
	clients,err := socket.Listen(cfg.GateSocket,os.Getuid(),logger)
	if err != nil{return fmt.Errorf("сокет гейта: %w",err)}

	agents,err := socket.Listen(cfg.DoorSocket,os.Geteuid(),logger)
	if err != nil {return fmt.Errorf("сокет двери: %w",err)}

	doors := []*http.Server{
		newServer("",fromGate(handler)),//клиентс

		newServer("",agenttransport.NewHandler(hub,hostStore,signer,ctx,logger)),//пк
	}
	serverErr := make(chan error,len(doors))
	
	go func(){serverErr <- doors[0].Serve(clients)}()
	go func(){serverErr <- doors[1].Serve(agents)}()

	for _,door := range doors{defer func(){_ = door.Close()}()}
	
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