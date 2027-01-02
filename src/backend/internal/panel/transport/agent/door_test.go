package agenttransport

import (
	"bufio"
	"context"
	"crypto/ed25519"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/hosts"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/servers"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/servers/remote"
	"github.com/bearbine/EasyGround/src/backend/internal/protocol"
)

type oneHost struct{}
func (oneHost) Get(_ context.Context,id string)(hosts.Host,error){
	if id != "1"{return hosts.Host{},hosts.ErrNotFound}
	return hosts.Host{ID:id},nil
}

//подписывает вместо кипера
var testKey = ed25519.NewKeyFromSeed(make([]byte,32))
type testSigner struct{}
func(testSigner) SignCommand(_ context.Context,host,call string,text []byte)([]byte,error){return ed25519.Sign(testKey,protocol.TextToSign(host,call,text)),nil}

//========================================================

func TestDoor(t *testing.T){
	hub := remote.NewHub()
	closing,closePanel := context.WithCancel(t.Context())
	defer closePanel()
	panel := httptest.NewServer(NewHandler(hub,oneHost{},testSigner{},closing,slog.New(slog.DiscardHandler)))
	defer panel.Close()

	ctx,cancel := context.WithTimeout(t.Context(),5*time.Second)
	defer cancel()
	
	ask := func(name string,want int,method,path,version,body string) *http.Response{
		r,_ := http.NewRequestWithContext(ctx,method,panel.URL+path,strings.NewReader(body))
		r.Header.Set(protocol.VersionHeader,version)
		response,err := panel.Client().Do(r)
		if err != nil{t.Fatalf("%s: %v",name,err)}
		t.Cleanup(func(){_ = response.Body.Close()})
		if response.StatusCode != want{t.Errorf("%s: ответ %d, хотя %d",name,response.StatusCode,want)}
		return response
	}


	ask("старый агент",400,"GET","/agent/1/commands","0","")
	ask("незнакомый пк",404,"GET","/agent/2/commands",strconv.Itoa(protocol.Version),"")

	rows := bufio.NewScanner(ask("свой пк",200,"GET","/agent/1/commands",strconv.Itoa(protocol.Version),"").Body)
	readRow(t,rows,&protocol.Handshake{})

	state := make(chan servers.State,1)
	go func(){
		got,_ := hub.Runner("1").State(ctx,"22222222-2222-4222-8222-222222222222")
		state <- got
	}()
	var command protocol.Command
	readRow(t,rows,&command)

	answer := `{"id":"`+command.ID+`","state":"running"}`
	ask("кривой ответ",400,"POST","/agent/1/answers","",answer+"}")
	ask("огромный ответ",400,"POST","/agent/1/answers","",answer+strings.Repeat(" ",protocol.MaxAnswer))
	ask("чужой пк",400,"POST","/agent/2/answers","",answer)
	ask("норм ответ",204,"POST","/agent/1/answers","",answer)
	ask("второй раз",400,"POST","/agent/1/answers","",answer)
	if got := <-state; got != servers.Running{t.Errorf("состояние: %q",got)}

	closePanel()
	if rows.Scan() || rows.Err() != nil{t.Errorf("панель выключили, а связь висит: %v",rows.Err())}
}

//читаю строку от панели
func readRow(t *testing.T,rows *bufio.Scanner,message interface{Check() error}){
	t.Helper()
	rows.Scan()
	text,err := protocol.CheckSign(testKey.Public().(ed25519.PublicKey),"1","",rows.Bytes())
	if err == nil{err = protocol.Read(text,message)}
	if err != nil{t.Fatalf("строка от панели: %v",err)}
}