package proxy

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bearbine/EasyGround/src/backend/internal/socket"
)

//==============================================

//клиент врет про свой адрес
//босс видит настоящий
func TestProxyAddr(t *testing.T){
	logger,path := slog.New(slog.DiscardHandler),filepath.Join(t.TempDir(),"boss")
	listener,err := socket.Listen(path,os.Getuid(),logger)
	if err != nil{t.Fatalf("сокет босса: %v",err)}
	seen := make(chan *http.Request,1)//что дошло до босса
	boss := &http.Server{ReadHeaderTimeout:time.Second,Handler:http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){seen <- r})}
	defer func(){_ = boss.Close()}()
	go func(){_ = boss.Serve(listener)}()
	gate := httptest.NewServer(newHandler(path,logger))
	defer gate.Close()

	file := "/api/a%2Fb/%D0%BC%D0%BE%D0%B4%20%231?limit=5"
	r,err := http.NewRequestWithContext(t.Context(),http.MethodGet,gate.URL+file,nil)
	if err != nil{t.Fatalf("запрос: %v",err)}
	r.Header.Set(AddrHeader,"1.2.3.4:5")
	response,err := http.DefaultClient.Do(r)
	if err != nil{t.Fatalf("гейт: %v",err)}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusOK{t.Fatalf("гейт: %s",response.Status)}

	got := <-seen
	if addr := got.Header.Get(AddrHeader); !strings.HasPrefix(addr,"127.0.0.1:"){t.Errorf("адрес %s, хотя 127.0.0.1",addr)}
	if got.RequestURI != file{t.Errorf("путь %s, хотя %s",got.RequestURI,file)}
}

//без шифра чужим адресам нельзя
func TestProxyPublicAddr(t *testing.T){
	ctx,cancel := context.WithTimeout(t.Context(),time.Second)
	defer cancel()
	if err := Run(ctx,"0.0.0.0:0","",slog.New(slog.DiscardHandler)); err == nil{t.Fatal("открыл порт для всех")}
}