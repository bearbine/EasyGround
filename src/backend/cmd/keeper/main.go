package main

import (
	"context"
	"encoding/base64"
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/bearbine/EasyGround/src/backend/internal/build"
	"github.com/bearbine/EasyGround/src/backend/internal/keeper"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/auth"
	"github.com/bearbine/EasyGround/src/backend/internal/socket"
)

//======================================

func main(){os.Exit(run())}

//запуск кипера
func run() int{
	path := flag.String("socket",filepath.Join(os.Getenv("XDG_RUNTIME_DIR"),"easyground-keeper.sock"),"сокет для панели")
	folder := flag.String("keys",filepath.Join(os.Getenv("HOME"),".local","share","easyground"),"папка с ключами")
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stderr,nil))
	ctx,stop := signal.NotifyContext(context.Background(),os.Interrupt,syscall.SIGTERM)
	
	defer stop()

	k,err := keeper.New(*folder,logger)
	if err != nil{logger.Error("ключи","folder",*folder,"error",err); return 1}
	listener,err := socket.Listen(*path,os.Getuid(),logger)
	if err != nil{logger.Error("сокет","path",*path,"error",err); return 1}

	server := &http.Server{Handler:keeper.NewHandler(k),ReadTimeout:5*time.Second,WriteTimeout:5*time.Second,IdleTimeout: time.Minute}
	context.AfterFunc(ctx,func(){_ = server.Close()})

	logger.Info("запуск","commit",build.Commit(),"socket",*path,"keys",*folder,"password_key",auth.Fingerprint(k.PasswordKey()),"command_key",base64.RawURLEncoding.EncodeToString(k.CommandKey()))
	if err := server.Serve(listener); !errors.Is(err,http.ErrServerClosed){logger.Error("кипер упал","error",err); return 1}
	logger.Info("остановлен")

	return 0
}