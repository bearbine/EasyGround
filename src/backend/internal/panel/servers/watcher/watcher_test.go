package watcher

import(
	"context"
	"log/slog"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"
	"strings"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/servers"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/servers/fake"
)

var testSpec = servers.Spec{Jar:"paper.jar",Java:21,Memory:4,Cores:2}

type fakeStore struct{
	mu sync.Mutex
	list []servers.Server
}

//======
func (s *fakeStore) All(ctx context.Context)([]servers.Server,error){
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.list),nil
}

func (s *fakeStore) Remove(ctx context.Context,id string) error{
	s.mu.Lock()
	defer s.mu.Unlock()
	s.list = nil
	return nil
}

func (s *fakeStore) press(wanted servers.Wanted){
	s.mu.Lock()
	defer s.mu.Unlock()
	s.list[0].Wanted = wanted
}
func (s *fakeStore) Restarted(ctx context.Context,id string) error{
	s.press(servers.WantRunning)
	return nil
}

//==========

//завис раннер
type stuckRunner struct{servers.Runner}
func (stuckRunner) State(ctx context.Context,id string)(servers.State,error){
	<-ctx.Done()
	return "",ctx.Err()
}

//==========================================

//запуск вотчера
func startWatcher(t *testing.T,runner *fake.Runner)(w *Watcher,store *fakeStore,check func(step string,want servers.State)){
	store = &fakeStore{list:[]servers.Server{{ID:"1",HostID:"pc",Port:25565,Wanted:servers.WantRunning,Spec:testSpec}}}
	w = New(store,func(string) servers.Runner{return runner},slog.New(slog.DiscardHandler))
	go w.Run(t.Context())

	return w,store,func(step string,want servers.State){
		t.Helper()
		if got,err := runner.State(t.Context(),"1"); err != nil || got != want{t.Fatalf("%s: %q %v, хотя %q",step,got,err,want)}
	}
}

//тест start stop delete
func TestWatcherButtons(t *testing.T){
	synctest.Test(t,func(t *testing.T){
		runner := fake.New()
		runner.LoseNext()
		w,store,check := startWatcher(t,runner)
		time.Sleep(time.Minute)
		check("start",servers.Running)

		runner.SetOffline(true)
		time.Sleep(time.Minute)
		if seen,_ := w.Seen("1"); seen.State != servers.Running || time.Since(seen.At) < 50*time.Second{t.Fatalf("без связи: %+v",seen)}
		runner.SetOffline(false)

		lines,err := runner.Console(t.Context(),"1",0)
		if err != nil{t.Fatalf("консоль: %v",err)}
		store.mu.Lock()
		store.list[0].Memory = 8
		store.mu.Unlock()
		store.press(servers.WantRestart)
		time.Sleep(time.Minute)
		check("restart",servers.Running)
		var last string
		for len(lines) > 0{last += (<-lines).Text+"\n"}
		if want := "сервер теперь stopped\nзапускаю paper.jar, java 21, 8 гб, ядер 2, порт 25565\nсервер теперь running\n"; !strings.HasSuffix(last,want){t.Fatalf("restart: %s, хотя в конце %s",last,want)}

		store.press(servers.WantStopped)
		time.Sleep(time.Minute)
		check("stop",servers.Stopped)

		store.press(servers.WantDeleted)
		time.Sleep(time.Minute)
		if left,_ := store.All(t.Context()); len(left) != 0{t.Fatal("нажали удалить, а он еще в базе")}
	})
}

//случай с упавшим сервером
func TestWatcherCrash(t *testing.T){
	synctest.Test(t,func(t *testing.T){
		runner := fake.New()
		w,_,check := startWatcher(t,runner)
		time.Sleep(time.Minute)

		runner.Crash("1")
		time.Sleep(time.Minute)
		check("упал первый раз",servers.Running)
		runner.Crash("1")
		time.Sleep(time.Hour)
		check("упал второй раз",servers.Crashed)
		if seen,_ := w.Seen("1"); !seen.GaveUp{t.Fatalf("не видно что сдался: %+v",seen)}

		w.Wake("1")
		time.Sleep(time.Minute)
		check("после кнопки",servers.Running)

		for range 3{
			time.Sleep(time.Hour)
			runner.Crash("1")
			time.Sleep(time.Minute)
			check("редко падает",servers.Running)
		}
	})
}

//cлучай если завис ктото
func TestWatcherStuckHost(t *testing.T){
	synctest.Test(t,func(t *testing.T){
		good := fake.New()
		store := &fakeStore{list:[]servers.Server{
			{ID:"2",HostID:"stuck",Wanted:servers.WantRunning,Spec:testSpec},
			{ID:"1",HostID:"good",Wanted:servers.WantRunning,Spec:testSpec},
		}}
		runners := map[string]servers.Runner{"stuck":stuckRunner{},"good":good}
		go New(store,func(hostID string) servers.Runner{return runners[hostID]},slog.New(slog.DiscardHandler)).Run(t.Context())

		time.Sleep(30*time.Second)
		good.Crash("1")
		time.Sleep(30*time.Second)
		if got,err := good.State(t.Context(),"1"); err != nil || got != servers.Running{t.Fatalf("сервер на хорошем пк: %q %v, хотя running",got,err)}
	})
}