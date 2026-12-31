package fake

import (
	"context"
	"sync"
	"time"
	"fmt"
	"io"
	"strings"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/servers"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/servers/console"
)

//скок фейк грузится и выключается
const(
	StartTime = 5*time.Second
	StopTime = 2*time.Second
)

//фейк серв
type server struct{
	state servers.State //какой щас
	next servers.State //каким будет
	at time.Time //когда будет
	spec servers.Spec //спек
	port int //порт
	console *console.Console
}

//ниче не делает, вид ток
//типичная блонд
type Runner struct{
	mu sync.Mutex
	servers map[string]*server
	offline bool //связи нет
	fail error // этой ошибкой 
	lose bool // некст команду сделает
}

const evilName = "\x1b[2Jplugin.jar"

//===========================================================================

//новые фейк без сервер
func New() *Runner{return &Runner{servers:make(map[string]*server)}}

//создаю
func (r *Runner) Create(ctx context.Context,id string, port int, spec servers.Spec) error{
	return r.command(func() error{
		if err := spec.Validate(); err != nil{return err}
		if r.servers[id] == nil{r.servers[id] = &server{state:servers.Stopped,console:console.New()}}
		r.servers[id].spec,r.servers[id].port = spec,port
		return nil
	})
}

//врубаю
func (r *Runner) Start(ctx context.Context,id string) error{
	return r.command(func() error{
		s,err := r.find(id)
		if err != nil{return err}
		if s.state == servers.Starting || s.state == servers.Running{return nil}
		s.console.Write(fmt.Sprintf("запускаю %s, порт %d",s.spec.Text(),s.port))
		s.move(servers.Starting,servers.Running,StartTime)

		return nil
	})
}

//вырубаю
func (r *Runner) Stop(ctx context.Context,id string) error{
	return r.command(func() error{
		s,err := r.find(id)
		if err != nil{return err}
		if s.state == servers.Starting || s.state == servers.Running{s.move(servers.Stopping,servers.Stopped,StopTime)}
		
		return nil
	})
}

//снос
func (r *Runner) Delete(ctx context.Context,id string) error{
	return r.command(func() error{
		delete(r.servers,id)
		
		return nil
	})
}

//состояние
func (r *Runner) State(ctx context.Context,id string)(servers.State,error){
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.offline{return "",servers.ErrOffline}

	s,err := r.find(id)
	if err != nil{return "",err}

	return s.state,nil
}

//поиск
func (r *Runner) find(id string)(*server,error){
	s := r.servers[id]
	if s == nil{return nil,servers.ErrNotFound}
	if s.next != "" && !time.Now().Before(s.at){
		s.state,s.next = s.next,""
		s.console.Write("сервер теперь "+string(s.state))
	}

	return s,nil
}

//перевод состояния
func (s *server) move(now,next servers.State,after time.Duration){s.state,s.next,s.at = now,next,time.Now().Add(after)}

//смотреть консоль
func (r *Runner) Console(ctx context.Context,id string,after int64)(<-chan console.Line,error){
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.offline{return nil,servers.ErrOffline}
	s,err := r.find(id)
	if err != nil{return nil,err}

	return s.console.Watch(ctx,after),nil
}

//команда
func (r *Runner) Send(ctx context.Context,id,command string) error{
	return r.command(func() error{
		s,err := r.find(id)
		if err != nil{return err}
		if s.state != servers.Running{return servers.ErrNotRunning}
		s.console.Write("> "+command)
		s.console.Write("выполнил: "+command)
		return nil
	})
}

//че в папке
func (r *Runner) List(ctx context.Context, id,path string)([]servers.File,error){
	if path != "."{return nil,servers.ErrNoFolder}

	return []servers.File{{Name:evilName,Size:5}},nil
}

//скачать файл
//есть ток plugin.jar
func (r *Runner) Get(ctx context.Context,id,path string)(servers.Content,error){
	if path != "plugin.jar"{return servers.Content{},servers.ErrNoFile}
	file := io.NopCloser(strings.NewReader("12345"))

	return servers.Content{Reader:file,Closer:file,Size:5},nil
}

//залить файл
func (r *Runner) Put(ctx context.Context,id,path,hash string,file servers.Content) error{
	_,err := io.Copy(io.Discard,file)
	return err
}

//файл в корзину
//есть ток plugin.jar
func (r *Runner) DeleteFile(ctx context.Context,id,path string) error{
	if path != "plugin.jar"{return servers.ErrNoFile}
	return nil
}