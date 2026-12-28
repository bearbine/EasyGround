package fake

import(
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/servers"	
)

//фейк под раннер
var _ servers.Runner = (*Runner)(nil)

//==============================================

//сначала все норм, а потом поломки
func TestRunner(t *testing.T){
	synctest.Test(t,func(t *testing.T){
		r,ctx := New(),t.Context()

		spec := servers.Spec{Jar:"paper.jar",Java:21,Memory:4,Cores:2}

		state := func(step string,want servers.State){
			t.Helper()
			if got,err := r.State(ctx,"1"); err != nil || got != want{t.Fatalf("%s: %q %v, хотя %q",step,got,err,want)}
		}

		ok := func(step string,err error){
			t.Helper()
			if err != nil{t.Fatalf("%s: %v",step,err)}
		}

		if err := r.Start(ctx,"1");
		!errors.Is(err,servers.ErrNotFound){t.Fatalf("запуск несозданного: %v, хотя ErrNotFound",err)}
		if err := r.Create(ctx,"1",25565,servers.Spec{Jar:"../evil.jar"}); !errors.Is(err,servers.ErrInvalidSpec){t.Fatalf("кривые настройки: %v, хотя ErrInvalidSpec",err)}

		ok("создание",r.Create(ctx,"1",25565,spec))
		state("создан",servers.Stopped)
		ok("запуск",r.Start(ctx,"1"))
		state("сразу после запуска",servers.Starting)
		time.Sleep(StartTime)
		state("запустился",servers.Running)
		ok("повтор создания",r.Create(ctx,"1",25565,spec))
		ok("повтор запуска",r.Start(ctx,"1"))
		state("повторы ничего не сломали",servers.Running)
		lines,err := r.Console(ctx,"1",0)
		ok("консоль",err)
		if line := <-lines; line.Text != "запускаю paper.jar, java 21, 4 гб, ядер 2, порт 25565"{t.Fatalf("настройки: %q",line.Text)}
		if line := <-lines; line.Text != "сервер теперь running"{t.Fatalf("консоль: %q",line.Text)}
		ok("команда",r.Send(ctx,"1","op vova"))
		if line := <-lines; line.Text != "> op vova"{t.Fatalf("после команды: %q",line.Text)}
		<-lines //ответ на команду
		ok("остановка",r.Stop(ctx,"1"))
		state("сразу после остановки",servers.Stopping)
		time.Sleep(StopTime)
		state("остановился",servers.Stopped)
		if err := r.Send(ctx,"1","op vova"); !errors.Is(err,servers.ErrNotRunning){t.Fatalf("команда выключенному: %v, хотя ErrNotRunning",err)}

		//команда не сработала
		broken := errors.New("диск полный")
		r.FailNext(broken)
		if err := r.Start(ctx,"1"); !errors.Is(err,broken){t.Fatalf("сбой: %v, хотя %v",err,broken)}
		state("после сбоя",servers.Stopped)

		//ответ потерялся, а команда сработала
		r.LoseNext()
		if err := r.Start(ctx,"1"); !errors.Is(err,servers.ErrOffline){t.Fatalf("потерянный ответ: %v, хотя ErrOffline",err)}
		state("после потери ответа",servers.Starting)

		//связи нету, а сервер грузится дальше
		r.SetOffline(true)
		if _,err := r.State(ctx,"1"); !errors.Is(err,servers.ErrOffline){t.Fatalf("без связи: %v, хотя ErrOffline",err)}
		time.Sleep(StartTime)
		r.SetOffline(false)
		state("связь вернулась",servers.Running)

		r.Crash("1")
		state("упал",servers.Crashed)
		ok("запуск упавшего",r.Start(ctx,"1"))
		r.Freeze("1")
		time.Sleep(time.Hour)
		state("завис",servers.Starting)

		ok("удаление",r.Delete(ctx,"1"))
		ok("повтор удаления",r.Delete(ctx,"1"))
		if _,err := r.State(ctx,"1"); !errors.Is(err,servers.ErrNotFound){t.Fatalf("удаленный: %v, хотя ErrNotFound",err)}
	})
}