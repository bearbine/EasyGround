package proxy

import(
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
)

//аддр клиента для босса
const AddrHeader = "X-Client-Addr"

//==============================================

//беру запрос клиент и к боссу в сокет
//дописываю адрес клиента
//босс бтв не видит
func newHandler(path string, logger *slog.Logger) http.Handler{
	boss := &url.URL{Scheme:"http",Host:"boss"}
	dial := func(ctx context.Context,_,_ string)(net.Conn,error){return socket.Dial(ctx,path,os.Getuid())}

	return &httputil.ReverseProxy{
		Transport:&http.Transport{DialContext:dial},
		Rewrite:func(r *httputil.ProxyRequest){
			r.SetURL(boss)
			r.Out.Header.Set(AddrHeader,r.In.RemoteAddr)
		},
		ErrorHandler:func(w http.ResponseWriter,r *http.Request,err error){
			logger.Warn("босс не ответил","error",err)
			http.Error(w,"панель не отвечает",http.StatusBadGateway)
		},
	}
}

//слушаю порт и передаю в сокет
func Run(ctx context.Context,addr,path string,logger *slog.Logger) error{
	addrPort,err := netip.ParseAddrPort(addr)
	if err != nil || !addrPort.Addr().IsLoopback(){return fmt.Errorf("адрес %q: пока только этот пк",addr)}

	server := &http.Server{Addr:addr,Handler:newHandler(path,logger),ReadHeaderTimeout:5*time.Second,IdleTimeout:time.Minute}
	context.AfterFunc(ctx,func(){_ = server.Close()})
	if err := server.ListenAndServe(); !errors.Is(err,http.ErrServerClosed){return err}

	return nil
}