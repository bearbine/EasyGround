package main

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"flag"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/bearbine/EasyGround/src/backend/internal/agent/connection"
	"github.com/bearbine/EasyGround/src/backend/internal/agent/docker"
	"github.com/bearbine/EasyGround/src/backend/internal/build"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/hosts"
	"github.com/bearbine/EasyGround/src/backend/internal/socket"
)

//=====================================================

func main(){os.Exit(run())}

//запуск раннера
func run() int{
	keeper := flag.String("keeper","","ключ кипера, он в его окне: command_key")
	path := flag.String("socket",filepath.Join(os.Getenv("XDG_RUNTIME_DIR"),"easyground-link.sock"),"сокет линка")
	host := flag.String("host","","ид этого пк")
	dockerPath := flag.String("docker",filepath.Join(os.Getenv("XDG_RUNTIME_DIR"),"docker.sock"),"сокет докера")
	folder := flag.String("servers",filepath.Join(os.Getenv("HOME"),"easyground","servers"),"папка с серверами")
	rulesPath := flag.String("rules",filepath.Join(os.Getenv("HOME"),".config","easyground","rules.json"),"правила")
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stderr,nil))
	hostID,err := hosts.NormalizeID(*host)
	if err != nil{
		logger.Error("нужен ид пк, он есть в команде hosts: runner -host <ид>","error",err)
		return 2
	}
	key,err := base64.RawURLEncoding.DecodeString(*keeper)
	if err != nil || len(key) != ed25519.PublicKeySize{
		logger.Error("нужен ключ кипера, он в его окне: runner -keeper <command_key>")
		return 2
	}
	ctx,stop := signal.NotifyContext(context.Background(),os.Interrupt,syscall.SIGTERM)
	runner,err := docker.New(*dockerPath,os.Getuid(),*folder,*rulesPath,logger)
	if err != nil{logger.Error("правила или папка серверов","rules",*rulesPath,"servers",*folder,"error",err);return 1}

	go runner.Clean(ctx)
	go runner.Keep(ctx)
	defer stop()

	logger.Info("запуск","commit",build.Commit(),"socket",*path,"servers",*folder,"host",hostID)

	 //сети нет, ток сокет
	 toLink := &http.Transport{DialContext:func(ctx context.Context,_,_ string)(net.Conn,error){return socket.Dial(ctx,*path,os.Getuid())}}
	 connection.New("link",hostID,key,runner,toLink,logger).Run(ctx)
	 logger.Info("остановлен")

	 return 0
}
