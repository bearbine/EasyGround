package connection

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	json "encoding/json/v2"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/hosts"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/servers"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/servers/fake"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/servers/remote"
	agenttransport "github.com/bearbine/EasyGround/src/backend/internal/panel/transport/agent"
	"github.com/bearbine/EasyGround/src/backend/internal/protocol"
)

//сеть
type wire struct{
	calls chan net.Conn
	mu sync.Mutex
	open []net.Conn
}

func (w *wire) Close() error{return nil}
func (w *wire) Addr() net.Addr{return &net.TCPAddr{}}
func (w *wire) Accept()(net.Conn,error){
	if call,ok := <-w.calls; ok{return call,nil}
	return nil,net.ErrClosed
}

//агент набирает панель
func (w *wire) dial(context.Context,string,string)(net.Conn,error){
	agent,panel := net.Pipe()
	w.mu.Lock()
	w.open = append(w.open,agent)
	w.mu.Unlock()
	w.calls <- panel
	return agent,nil
}

//рву все что открыто
func (w *wire) cut(){
	w.mu.Lock()
	defer w.mu.Unlock()
	for _,conn := range w.open{_ = conn.Close()}
	w.open = nil
}

//тормознутый раннер
type slowRunner struct{
	servers.Runner
	done atomic.Int32
}

type anyHost struct{}
func (anyHost) Get(_ context.Context,id string)(hosts.Host,error){return hosts.Host{ID:id},nil}

//обещает 10 байт, дает 3
type shortRunner struct{servers.Runner}
func (shortRunner) Get(context.Context,string,string)(servers.Content,error){
	file := io.NopCloser(strings.NewReader("123"))
	return servers.Content{Reader:file,Closer:file,Size:10},nil
}

//медленный юзер
type slowReader struct{io.Reader}
func (s slowReader) Read(p []byte)(int,error){time.Sleep(time.Minute); return s.Reader.Read(p)}

var goodHash = strings.Repeat("a",64)

const serverID = "22222222-2222-4222-8222-222222222222"

//подписывает вместо кипера
type testKeeper struct{key ed25519.PrivateKey}
func (k testKeeper) SignCommand(_ context.Context,host,call string,text []byte)([]byte,error){return ed25519.Sign(k.key,protocol.TextToSign(host,call,text)),nil}

//строка как от панели
func (k testKeeper) row(call string,message any) []byte{
	text,_ := json.Marshal(message)
	sign,_ := k.SignCommand(context.Background(),"1",call,text)
	return append(protocol.AddSign(sign,text),'\n')
}

//наш кипер и злой
var keeper = testKeeper{ed25519.NewKeyFromSeed([]byte(strings.Repeat("k",32)))}
var evil = testKeeper{ed25519.NewKeyFromSeed([]byte(strings.Repeat("e",32)))}

//=============================================================

//коннект к панели через агента
func connect(t *testing.T,panel http.Handler,runner servers.Runner) *wire{
	w := &wire{calls:make(chan net.Conn)}
	server := &http.Server{Handler:panel}
	go func(){_ = server.Serve(w)}()
	transport := &http.Transport{DialContext:w.dial}
	ctx,stop := context.WithCancel(context.Background())
	link := New("panel","1",keeper.key.Public().(ed25519.PublicKey),runner,transport,slog.New(slog.DiscardHandler))
	var agent sync.WaitGroup
	agent.Go(func(){link.Run(ctx)})

	t.Cleanup(func(){
		stop()
		agent.Wait()
		w.cut()
		transport.CloseIdleConnections()
		close(w.calls)
		_ = server.Close()
	})
	synctest.Wait()
	return w
}

//звонок в дверь
func TestLink(t *testing.T){
	synctest.Test(t,func(t *testing.T){
		hub := remote.NewHub()
		door := agenttransport.NewHandler(hub,anyHost{},keeper,t.Context(),slog.New(slog.DiscardHandler))
		var calls,streams atomic.Int32
		network := connect(t,http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
			if r.Method == http.MethodGet{calls.Add(1)}
			if strings.Contains(r.URL.Path,"/streams/"){streams.Add(1);defer streams.Add(-1)}
			door.ServeHTTP(w,r)
		}),fake.New())
		runner := hub.Runner("1")

		errCreate := runner.Create(t.Context(),serverID,25565,servers.Spec{Jar:"paper.jar",Java:21,Memory:4,Cores:2})
		errStart := runner.Start(t.Context(),serverID)
		time.Sleep(time.Hour)
		state,errState := runner.State(t.Context(),serverID)
		if err := errors.Join(errCreate,errStart,errState); err != nil || state != servers.Running{t.Fatalf("запуск: %q %v",state,err)}
		if calls.Load() != 1{t.Errorf("за час звонков %d, хотя 1",calls.Load())}

		view,leave := context.WithCancel(t.Context())
		lines,err := runner.Console(view,serverID,0)
		if err != nil{t.Fatalf("консоль: %v",err)}
		if err := runner.Send(t.Context(),serverID,"list"); err != nil{t.Fatalf("команда: %v",err)}
		var last int64
		for line := range lines{last = line.N; if line.Text == "> list"{break}}
		again,err := runner.Console(view,serverID,last)
		if err != nil{t.Fatalf("консоль заново: %v",err)}
		if line := <-again; line.N != last+1{t.Errorf("продолжил с %d, хотя с %d",line.N,last+1)}

		leave()
		time.Sleep(time.Second)
		if streams.Load() != 0{t.Errorf("вьюер ушел, а потоков %d",streams.Load())}

		network.cut()
		synctest.Wait()
		if err := runner.Stop(t.Context(),serverID); !errors.Is(err,servers.ErrOffline){t.Errorf("обрыв: %v, хотя ErrOffline",err)}
		time.Sleep(2*firstPause)
		if err := runner.Stop(t.Context(),serverID); err != nil{t.Errorf("после перезвона: %v",err)}
	})
}

//остановка тормознутого
func (r *slowRunner) Stop(ctx context.Context,_ string) error{
	select{
	case <-time.After(20*time.Second):
		r.done.Add(1)
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

//100 дел взял, 101 нет
//связь упала, дела доделал
func TestLinkWork(t *testing.T){
	synctest.Test(t,func(t *testing.T){
		hub,slow := remote.NewHub(),&slowRunner{}
		network := connect(t,agenttransport.NewHandler(hub,anyHost{},keeper,t.Context(),slog.New(slog.DiscardHandler)),slow)
		stop := func() error{return hub.Runner("1").Stop(t.Context(),serverID)}

		var askers sync.WaitGroup
		for range maxWork{askers.Go(func(){_ = stop()})}
		synctest.Wait()
		if err := stop(); err == nil || !strings.Contains(err.Error(),errBusy.Error()){t.Errorf("лишняя команда: %v, хотя агент занят",err)}

		network.cut()
		askers.Wait()
		time.Sleep(commandTime)
		if slow.done.Load() != maxWork{t.Errorf("доделал %d, хотя %d",slow.done.Load(),maxWork)}
		if err := stop(); !errors.Is(err,servers.ErrOffline){t.Errorf("места не освободились: %v",err)}
	})
}

//0 шлет команду два раза. делаю раз
//31 перезвонил, панель молчит
//63 перезвонил, команда старая. не делаю
func TestLinkSilence(t *testing.T){
	synctest.Test(t,func(t *testing.T){
		panelNow := func() time.Time{return time.Now().AddDate(-1,0,0)}
		stop := protocol.Command{ID:rand.Text(),Until:panelNow().Add(10*time.Second),Do:protocol.Stop,Server:serverID}
		var calls atomic.Int32
		slow := &slowRunner{}
		connect(t,http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
			if r.Method != http.MethodGet{return}
			if calls.Add(1) == 2{<-r.Context().Done();return}
			for _,message := range []any{protocol.Handshake{Version:protocol.Version,Now:panelNow()},stop,stop}{
				_,_ = w.Write(keeper.row(r.Header.Get(protocol.CallHeader),message))
			}
			_ = http.NewResponseController(w).Flush()
			<-r.Context().Done()
		}),slow)

		time.Sleep(silence-time.Second)
		if calls.Load() != 1{t.Errorf("рано перезвонил: %d",calls.Load())}
		time.Sleep(silence+5*firstPause)
		if calls.Load() != 3{t.Errorf("звонков %d, хотя 3",calls.Load())}
		time.Sleep(commandTime)
		if slow.done.Load() != 1{t.Errorf("сделал %d раз, хотя 1",slow.done.Load())}
	})
}

//файл дошел не весь
func TestLinkFile(t *testing.T){
	synctest.Test(t,func(t *testing.T){
		hub := remote.NewHub()
		connect(t,agenttransport.NewHandler(hub,anyHost{},keeper,t.Context(),slog.New(slog.DiscardHandler)),shortRunner{})
		file,err := hub.Runner("1").Get(t.Context(),serverID,"world.zip")
		if err != nil{t.Fatalf("файл: %v",err)}
		defer func(){_ = file.Close()}()
		if text,err := io.ReadAll(file); err == nil{t.Errorf("пришло %d из %d, а ошибки нет",len(text),file.Size)}
	})
}

//раннер сверяет че пришло
type putRunner struct{servers.Runner}
func (putRunner) Put(_ context.Context,_,path,hash string,file servers.Content) error{
	text,err := io.ReadAll(file)
	if err != nil{return err}
	if path != "mods/my.jar" || hash != goodHash || file.Size != int64(len(text)){return servers.ErrBadFile}

	return nil
}

//файл от панели до раннера
func TestLinkPut(t *testing.T){
	synctest.Test(t,func(t *testing.T){
		hub := remote.NewHub()
		connect(t,agenttransport.NewHandler(hub,anyHost{},keeper,t.Context(),slog.New(slog.DiscardHandler)),putRunner{})
		put := func(size int64) error{
			file := slowReader{strings.NewReader(strings.Repeat("x",5000))}
			return hub.Runner("1").Put(t.Context(),serverID,"mods/my.jar",goodHash,servers.Content{Reader:file,Size:size})
		}

		if err := put(5000); err != nil{t.Errorf("целый файл: %v",err)}
		if err := put(9000); err == nil{t.Error("пришло 5000 из 9000, а ошибки нет")}
	})
}

//злая дверь
//мне в последнее время так понравилось слово злой)
//1 подписала сама
//2 прислала с прошлого кола
//3 чистая
func TestLinkForged(t *testing.T){
	synctest.Test(t,func(t *testing.T){
		var calls atomic.Int32
		slow := &slowRunner{}
		connect(t,http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
			if r.Method != http.MethodGet{return}
			call := r.Header.Get(protocol.CallHeader)
			stop := protocol.Command{ID:rand.Text(),Until:time.Now().Add(10*time.Second),Do:protocol.Stop,Server:serverID}
			_,_ = w.Write(keeper.row(call,protocol.Handshake{Version:protocol.Version,Now:time.Now()}))
			switch calls.Add(1){
			case 1:
				_,_ = w.Write(evil.row(call,stop))
			case 2:
				_,_ = w.Write(keeper.row("прошлый",stop))
			case 3:
				_,_ = w.Write(keeper.row(call,stop))
			}
			_ = http.NewResponseController(w).Flush()
			<-r.Context().Done()
		}),slow)

		time.Sleep(time.Minute)
		if calls.Load() < 3{t.Fatalf("звонков %d, хотя 3",calls.Load())}
		if slow.done.Load() != 1{t.Errorf("сделал %d, хотя честная одна",slow.done.Load())}
	})
}