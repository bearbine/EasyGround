package proxy

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"net/netip"
	"net/url"
	"os"
	"time"

	"github.com/bearbine/EasyGround/src/backend/internal/socket"
	"github.com/bearbine/EasyGround/src/backend/internal/spamlog"
)

//аддр клиента для босса
const AddrHeader = "X-Client-Addr"

//==============================================

//беру запрос клиент и к боссу в сокет
//дописываю адрес клиента
//босс бтв не видит
func newHandler(path string, logger *slog.Logger) http.Handler{
	var silent spamlog.Log
	boss := &url.URL{Scheme:"http",Host:"boss"}
	dial := func(ctx context.Context,_,_ string)(net.Conn,error){return socket.Dial(ctx,path,os.Getuid())}

	return &httputil.ReverseProxy{
		Transport:&http.Transport{DialContext:dial},
		Rewrite:func(r *httputil.ProxyRequest){
			r.SetURL(boss)
			r.Out.Header.Set(AddrHeader,r.In.RemoteAddr)
		},
		ErrorHandler:func(w http.ResponseWriter,r *http.Request,err error){
			if errors.Is(err,context.Canceled){return}
			silent.Warn(logger,"босс не ответил","error",err)
			http.Error(w,"панель не отвечает",http.StatusBadGateway)
		},
	}
}

//слушаю порт и передаю в сокет
func Run(ctx context.Context,addr,path string,logger *slog.Logger) error{
	addrPort,err := netip.ParseAddrPort(addr)
	if err != nil || !addrPort.Addr().IsLoopback(){return fmt.Errorf("адрес %q: пока только этот пк",addr)}

	server := &http.Server{Handler:limit(logger,newHandler(path,logger)),ReadHeaderTimeout:5*time.Second,IdleTimeout:time.Minute}
	context.AfterFunc(ctx,func(){_ = server.Close()})
	listener,err := net.Listen("tcp",addr)
	if err != nil{return err}
	if err := server.Serve(deadlineListener{listener,slowClient}); !errors.Is(err,http.ErrServerClosed){return err}

	return nil
}