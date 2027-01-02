package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/app"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/config"
	"github.com/bearbine/EasyGround/src/backend/internal/build"
)

//========================
func main(){
	os.Exit(run())
}

//ретурним код завершения и позваляем делать дефер перед выходом
func run() int {
	//подкоманда создания админа: свои флаги, сервер не запускаем
	if len(os.Args) > 1 && os.Args[1] == "create-admin"{return runCreateAdmin(os.Args[2:])}
	//проверка аудита руками, сервер тоже не запускаем
	if len(os.Args) > 1 && os.Args[1] == "check-audit"{return runCheckAudit()}
	
	//адрес можно менять параметром -addr при запуске(не забыть)
	addr := flag.String("addr", "127.0.0.1:8080", "адрес гейта, его видит клиент")
	agentAddr := flag.String("agent-addr","127.0.0.1:8081","дверь для агентов")
	flag.Parse()

	//структурированные логи
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	//читаем и чекаем настройки до запуска
	cfg,err := config.Load()
	if err != nil{
		logger.Error("ошибка настроек","error",err)
		return 1
	}

	//CTRL+C иЛИ SIGTERM ОТМЕНЯЕТ КОНТЕКСТ
	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer stop()

	logger.Info("запуск","commit",build.Commit(),"addr", *addr,"agent_addr", *agentAddr)
	if err := app.Run(ctx, *addr, *agentAddr,cfg,logger); err != nil {
		logger.Error("завершение с ошибкой","error",err)
		return 1
	}
	logger.Info("остановлено")
	return 0
}