package remote

import(
	"context"
	"errors"
	"io"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/servers"
	"github.com/bearbine/EasyGround/src/backend/internal/protocol"
)

//====================================


//чужой пк ответить не может, свой ток один раз
func TestAnswer(t *testing.T){
	hub := NewHub()
	commands,_,leave := hub.Join("1")
	defer leave()

	var wg sync.WaitGroup
	for range 5{
		wg.Go(func(){
			err := hub.Runner("1").Stop(t.Context(),"s")
			if !errors.Is(err,servers.ErrNotRunning){t.Errorf("ответ: %v",err)}
		})
		wg.Go(func(){
			answer := protocol.NewAnswer((<-commands).ID,"",servers.ErrNotRunning)
			if err := hub.Answer("2",answer); !errors.Is(err,ErrUnknown){t.Errorf("чужой пк: %v",err)}
			if err := hub.Answer("1",answer); err != nil{t.Errorf("свой пк: %v",err)}
			if err := hub.Answer("1",answer); !errors.Is(err,ErrUnknown){t.Errorf("второй раз: %v",err)}
		})
	}
	wg.Wait()
}

//пк нет пк молчит пк перезвонил пк ушел
func TestOffline(t *testing.T){
	synctest.Test(t,func(t *testing.T){
		hub := NewHub()
		stop := func(name string,wait time.Duration){
			started := time.Now()
			err := hub.Runner("1").Stop(t.Context(),"s")
			if !errors.Is(err,servers.ErrOffline){t.Errorf("%s: %v",name,err)}
			if time.Since(started) != wait{t.Errorf("%s: ждал %v, хотя %v",name,time.Since(started),wait)}
			if len(hub.waiters) != 0{t.Errorf("%s: команда не забыта",name)}
		}
		stop("пк нет",0)

		commands,_,leaveOld := hub.Join("1")
		stop("молчит",answerTime)
		<-commands

		joined := make(chan func(),1)
		go func(){
			<-commands
			_,_,leave := hub.Join("1")
			joined <- leave
		}()
		stop("перезвонил",0)

		leaveOld()
		if hub.links["1"] == nil{t.Error("старая связь снесла новую")}
		(<-joined)()
		stop("ушел",0)
	})
}

//вьюер получил строку и ушел а серв молчит
//поток должен закрыться сам
func TestConsole(t *testing.T){
	synctest.Test(t,func(t *testing.T){
		hub := NewHub()
		commands,_,leave := hub.Join("1")
		defer leave()
		body,agent := io.Pipe()
		done := make(chan error,1)
		go func(){
			id := (<-commands).ID
			if err := hub.Stream("2",id,body,nil); !errors.Is(err,ErrUnknown){t.Errorf("чужой пк: %v",err)}
			done <- hub.Stream("1",id,body,func(){_ = body.Close()})
		}()

		ctx,cancel := context.WithCancel(t.Context())
		lines,err := hub.Runner("1").Console(ctx,"s",0)
		if err != nil{t.Fatal(err)}
		_,_ = io.WriteString(agent,`{"n":1,"text":"Done\nid: 9"}`+"\n")
		if line := <-lines; line.N != 1 || line.Text != "Doneid: 9"{t.Errorf("строка: %+v",line)}

		cancel()
		if err := <-done; err != nil{t.Errorf("поток: %v",err)}
		if _,ok := <-lines; ok{t.Error("консоль не закрылась")}
	})
}

//29 живой говорит я живой. обоих держу
//58 молчун молчит 58. молчун отрезан, живой на связи
//60 живой молчит 31.отрезан и живой
func TestAlive(t *testing.T){
	synctest.Test(t,func(t *testing.T){
		hub := NewHub()
		_,silent,leave1 := hub.Join("1")
		defer leave1()
		_,alive,leave2 := hub.Join("2")
		defer leave2()

		time.Sleep(silence-time.Second)
		hub.Alive("2")
		hub.Alive("3")
		time.Sleep(silence-time.Second)
		if silent.Err() == nil{t.Error("держу молчуна")}
		if alive.Err() != nil{t.Error("отрезал живого")}

		time.Sleep(2*time.Second)
		if alive.Err() == nil{t.Error("держу пропавшего")}
	})
}