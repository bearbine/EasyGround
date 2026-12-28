package main

import(
	"context"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/bearbine/EasyGround/src/backend/internal/agent/link"
	"github.com/bearbine/EasyGround/src/backend/internal/build"
	"github.com/bearbine/EasyGround/src/backend/internal/socket"	
)

//==============================================

func main(){os.Exit(run())}

//запуска линка
func run() int{
	panel := flag.String("panel","127.0.0.1:8081","адрес панели")
	path := flag.String("socket",filepath.Join(os.Getenv("XDG_RUNTIME_DIR"),"easyground-link.sock"),"сокет для раннера")
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stderr,nil))
	ctx,stop := signal.NotifyContext(context.Background(),os.Interrupt,syscall.SIGTERM)
	defer stop()

	runners,err := socket.Listen(*path,os.Getuid(),logger)
	if err != nil{logger.Error("сокет","path",*path,"error",err);return 1}
	logger.Info("запуск","commit",build.Commit(),"panel",*panel,"socket",*path)
	if err := link.Run(ctx,runners,*panel,logger); err != nil{logger.Error("линк упал","error",err);return 1}
	logger.Info("остановлен")

	return 0
}