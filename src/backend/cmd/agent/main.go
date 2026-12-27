package main

import(
	"context"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/bearbine/EasyGround/src/backend/internal/agent/connection"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/hosts"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/servers/fake"
	"github.com/bearbine/EasyGround/src/backend/internal/build"
)

//=====================================================

func main(){os.Exit(run())}

//запуск агента
func run() int{
	panel := flag.String("panel","127.0.0.1:8081","адрес панели")
	host := flag.String("host","","ид этого пк")
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stderr,nil))
	hostID,err := hosts.NormalizeID(*host)
	if err != nil{
		logger.Error("нужен ид пк, он есть в команде hosts: agent -host <ид>","error",err)
		return 2
	}
	 ctx,stop := signal.NotifyContext(context.Background(),os.Interrupt,syscall.SIGTERM)
	 defer stop()

	 logger.Info("запуск","commit",build.Commit(),"panel",*panel,"host",hostID)
	 
	 connection.New(*panel,hostID,fake.New(),&http.Transport{},logger).Run(ctx)
	 logger.Info("остановлен")

	 return 0
}
