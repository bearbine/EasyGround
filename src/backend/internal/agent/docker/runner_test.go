package docker

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"fmt"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/servers"
	"github.com/bearbine/EasyGround/src/backend/internal/agent/rules"
)

//скрипт вместо майна
//пишет че видно
const spy = `{ id -u; cat /sys/fs/cgroup/memory.max /sys/fs/cgroup/memory.swap.max /sys/fs/cgroup/cpu.max /sys/fs/cgroup/pids.max
grep -E 'CapBnd|NoNewPrivs|Seccomp:' /proc/self/status | tr -d '\t'
touch /var/tmp/evil 2>/dev/null || echo диск закрыт
touch /data/evil 2>/dev/null || echo чужое закрыто; } > walls
echo 1 >> world; read -r line; [ "$line" = сломайся ] && exit 0
echo "Done (0.1s)! For help"
while read -r line; do echo "услышал $line"; [ "$line" = stop ] && [ ! -e /tmp/stuck ] && exit 0; [ "$line" = зависни ] && touch /tmp/stuck; done`

//сервер в настоящем докере
func TestRunner(t *testing.T){
	c,ctx,folder := openDocker(t),t.Context(),t.TempDir()
	rulesPath := filepath.Join(t.TempDir(),"rules.json")
	setRules := func(text string){
		t.Helper()
		if err := os.WriteFile(rulesPath,[]byte(text),0o600); err != nil{t.Fatalf("правила: %v",err)}
	}
	const standard = `{"memory":7,"cores":4,"java":[21],"image":"eclipse-temurin:{java}-jre","java_memory":70,"processes":512,"stop_minutes":2}`
	setRules(standard)
	r,err := New("",0,folder,rulesPath,slog.New(slog.DiscardHandler))
	if err != nil{t.Fatalf("раннер: %v",err)}
	r.minute = 150*time.Millisecond
	var locked int
	r.lock = func(_ context.Context,memory int) error{locked = memory;return nil}
	r.docker,r.command = c,func(servers.Spec) []string{return []string{"bash","-c",spy}}

	const id = "00000000-0000-4000-8000-000000000000"
	t.Cleanup(func(){//если упадет на середине
		ctx := context.Background()
		_ = c.ask(ctx,"DELETE",container(id)+"?force=1",nil,nil)
		_ = r.remove(ctx,network(id))
		_ = r.wipe(ctx,id)
	})
	spec := servers.Spec{Jar:"paper.jar",Java:21,Memory:4,Cores:2}
	ok := func(step string,err error){
		t.Helper()
		if err != nil{t.Fatalf("%s: %v",step,err)}
	}
	state := func(step string,want servers.State){
		t.Helper()
		if got,err := r.State(ctx,id); err != nil || got != want{t.Fatalf("%s: %q %v, хотя %q",step,got,err,want)}
	}
	read := func(file string,lines int) string{
		t.Helper()
		for range 50{
			text,_ := os.ReadFile(filepath.Join(folder,id,"server",file))
			if strings.Count(string(text),"\n") >= lines{return string(text)}
			time.Sleep(100*time.Millisecond)
		}
		t.Fatalf("майн не написал %s",file)
		return ""
	}
	hear := func(r *Runner,want string){
		t.Helper()
		ctx,stop := context.WithTimeout(ctx,5*time.Second)
		defer stop()
		lines,err := r.Console(ctx,id,0)
		ok("консоль",err)
		for line := range lines{if line.Text == want{return}}
		t.Fatalf("в консоли нет: %s",want)
	}
	wait := func(step string,want servers.State){
		t.Helper()
		for range 50{
			if got,_ := r.State(ctx,id); got == want{return}
			time.Sleep(100*time.Millisecond)
		}
		state(step,want)
	}


	//======

	if err := r.Start(ctx,id); !errors.Is(err,servers.ErrNotFound){t.Fatalf("запуск несозданного: %v, хотя ErrNotFound",err)}
	if err := r.Create(ctx,"../evil",25664,spec); err == nil{t.Fatal("вылез из своей папки")}
	ok("создание",r.Create(ctx,id,25664,spec))
	state("создан",servers.Stopped)

	//грузится пока не скажет Done
	ok("запуск",r.Start(ctx,id))
	state("грузится",servers.Starting)
	if err := r.Send(ctx,id,"list"); !errors.Is(err,servers.ErrNotRunning){t.Errorf("команда пока грузится: %v, хотя ErrNotRunning",err)}
	ok("догрузился",r.server(id).send(ctx,"грузись"))
	wait("сказал Done",servers.Running)
	ok("повтор запуска",r.Start(ctx,id))
	ok("повтор создания",r.Create(ctx,id,25664,spec))

	//так должен видеть мир
	want := "1000\n4294967296\n0\n200000 100000\n512\nCapBnd:0000000000000000\nNoNewPrivs:1\nSeccomp:2\nдиск закрыт\nчужое закрыто\n"
	if got := read("walls",10); got != want{t.Errorf("стены:\n%s\nхотя\n%s",got,want)}
	ok("команда",r.Send(ctx,id,"op vova"))
	hear(r,"услышал op vova")
	var plugged struct{Containers map[string]any}
	ok("сеть",c.ask(ctx,"GET",network(id),nil,&plugged))
	if len(plugged.Containers) != 1{t.Errorf("в сети сервера %d, хотя 1",len(plugged.Containers))}

	//раннер перезапустили, сервер работал дальше
	const neighbour = "00000000-0000-4000-8000-000000000001"
	t.Cleanup(func(){
		ctx := context.Background()
		_ = c.ask(ctx,"DELETE",container(neighbour)+"?force=1",nil,nil)
		_ = r.remove(ctx,network(neighbour))
		_ = r.wipe(ctx,neighbour)
	})
	if locked != 7{t.Errorf("замок %d гб, хотя 7",locked)}
	if err := r.Create(ctx,neighbour,25663,servers.Spec{Jar:"paper.jar",Java:17,Memory:4,Cores:2}); !errors.Is(err,rules.ErrForbidden){t.Errorf("чужая java: %v, хотя ErrForbidden",err)}
	ok("сосед",r.Create(ctx,neighbour,25663,spec))
	if err := r.Start(ctx,neighbour); !errors.Is(err,rules.ErrForbidden){t.Errorf("4+4 из 7: %v, хотя ErrForbidden",err)}
	setRules("{")
	if err := r.Start(ctx,neighbour); !errors.Is(err,rules.ErrForbidden){t.Errorf("сломали файл: %v, хотя старые правила",err)}
	setRules(strings.Replace(standard,"7","8",1))
	ok("стало 8",r.Start(ctx,neighbour))
	if locked != 8{t.Errorf("замок %d гб, хотя 8",locked)}
	fresh,err := New("",0,folder,rulesPath,slog.New(slog.DiscardHandler))
	if err != nil{t.Fatalf("новый раннер: %v",err)}
	fresh.docker = c
	hear(fresh,"Done (0.1s)! For help")
	ok("команда от нового",fresh.Send(ctx,id,"list"))
	hear(r,"услышал list")

	//убили, мир живой в новом контейнере
	ok("убийство",c.ask(ctx,"POST",container(id)+"/kill",nil,nil))
	ok("ждем",c.ask(ctx,"POST",container(id)+"/wait",nil,nil))
	state("убит",servers.Crashed)
	if err := r.Send(ctx,id,"list"); !errors.Is(err,servers.ErrNotRunning){t.Errorf("команда убитому: %v, хотя ErrNotRunning",err)}
	ok("новый контейнер",errors.Join(r.Create(ctx,id,25664,spec),r.Start(ctx,id)))
	read("world",2)

	//сам сохранил и вышел
	ok("догрузился",r.server(id).send(ctx,"грузись"))
	wait("новый контейнер",servers.Running)
	ok("стоп",errors.Join(r.Stop(ctx,id),r.Stop(ctx,id)))
	hear(r,"услышал stop")
	wait("вышел сам",servers.Stopped)

	//завис 
	//докер убил
	ok("снова",errors.Join(r.Create(ctx,id,25664,spec),r.Start(ctx,id),r.server(id).send(ctx,"грузись")))
	wait("работает",servers.Running)
	ok("завис",r.Send(ctx,id,"зависни"))
	ok("стоп зависшему",r.Stop(ctx,id))
	state("выключается",servers.Stopping)
	wait("убит по просьбе",servers.Stopped)

	//выключил
	r.lookAround(ctx)
	state("не поднял выключенный",servers.Stopped)
	//упал = поднял
	//упал = хватит
	ok("снова",errors.Join(r.Create(ctx,id,25664,spec),r.Start(ctx,id)))
	for step,want := range []servers.State{servers.Starting,servers.Crashed}{
		ok("убийство",c.ask(ctx,"POST",container(id)+"/kill",nil,nil))
		ok("ждем",c.ask(ctx,"POST",container(id)+"/wait",nil,nil))
		r.lookAround(ctx)
		state(fmt.Sprintf("падение %d",step+1),want)
	}

	//вышел с кодом 0, но Done не сказал
	ok("сломанный",errors.Join(r.Create(ctx,id,25664,spec),r.Start(ctx,id),r.server(id).send(ctx,"сломайся")))
	wait("не поднялся",servers.Crashed)
	ok("последний",errors.Join(r.Create(ctx,id,25664,spec),r.Start(ctx,id)))

	if err := r.Delete(ctx,id); err == nil{t.Error("снес работающий")}
	ok("убийство",c.ask(ctx,"POST",container(id)+"/kill",nil,nil))
	ok("ждем",c.ask(ctx,"POST",container(id)+"/wait",nil,nil))
	ok("снос",errors.Join(r.Delete(ctx,id),r.Delete(ctx,id)))
	if err := c.ask(ctx,"GET",network(id),nil,nil); !errors.Is(err,errMissing){t.Errorf("сеть после сноса: %v, хотя errMissing",err)}
	if _,err := r.State(ctx,id); !errors.Is(err,servers.ErrNotFound){t.Errorf("после сноса: %v, хотя ErrNotFound",err)}

	//сегодня лежит, через неделю стерт
	bin := filepath.Join(folder,trash)
	today := filepath.Join(bin,time.Now().Format(time.DateOnly)+"_"+id)
	ok("рано чистить",r.emptyTrash(ctx))
	if text,err := os.ReadFile(filepath.Join(today,"server","world")); err != nil || len(text) == 0{t.Fatalf("мир не в корзинке: %v",err)}
	ok("старим",os.Rename(today,filepath.Join(bin,time.Now().Add(-keepTrash).AddDate(0,0,-1).Format(time.DateOnly)+"_"+id)))
	ok("чистка",r.emptyTrash(ctx))
	if list,err := os.ReadDir(bin); err != nil || len(list) != 0{t.Errorf("в корзинке осталось %d: %v",len(list),err)}
}