package main

import(
	"context"
	"flag"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/bearbine/EasyGround/src/backend/internal/agent/connection"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/hosts"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/servers/fake"
	"github.com/bearbine/EasyGround/src/backend/internal/build"
	"github.com/bearbine/EasyGround/src/backend/internal/socket"
)

//=====================================================

func main(){os.Exit(run())}

//запуск раннера
func run() int{
	path := flag.String("socket",filepath.Join(os.Getenv("XDG_RUNTIME_DIR"),"easyground-link.sock"),"сокет линка")
	host := flag.String("host","","ид этого пк")
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stderr,nil))
	hostID,err := hosts.NormalizeID(*host)
	if err != nil{
		logger.Error("нужен ид пк, он есть в команде hosts: runner -host <ид>","error",err)
		return 2
	}
	 ctx,stop := signal.NotifyContext(context.Background(),os.Interrupt,syscall.SIGTERM)
	 defer stop()

	logger.Info("запуск","commit",build.Commit(),"socket",*path,"host",hostID)

	 //сети нет, ток сокет
	 toLink := &http.Transport{DialContext:func(ctx context.Context,_,_ string)(net.Conn,error){return socket.Dial(ctx,*path,os.Getuid())}}
	 connection.New("link",hostID,fake.New(),toLink,logger).Run(ctx)
	 logger.Info("остановлен")

	 return 0
}
