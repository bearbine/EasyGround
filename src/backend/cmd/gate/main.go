package main

import(
	"context"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/bearbine/EasyGround/src/backend/internal/build"
	"github.com/bearbine/EasyGround/src/backend/internal/proxy"
)

//=======================

func main(){os.Exit(run())}

//запуск гейта
func run() int{
	addr := flag.String("addr","127.0.0.1:8080","порт для клиентов")
	path := flag.String("socket",filepath.Join(os.Getenv("XDG_RUNTIME_DIR"),"easyground-gate.sock"),"сокет босса")
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stderr,nil))
	ctx,stop := signal.NotifyContext(context.Background(),os.Interrupt,syscall.SIGTERM)
	defer stop()

	logger.Info("запуск","commit",build.Commit(),"addr",*addr,"socket",*path)
	if err := proxy.Run(ctx,*addr,*path,logger); err != nil{logger.Error("гейт упал","error",err);return 1}
	logger.Info("остановлен")

	return 0
}