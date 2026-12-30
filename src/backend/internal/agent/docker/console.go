package docker

import(
	"bufio"
	"context"
	"encoding/binary"
	"io"
	"sync"
	"time"
	"regexp"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/servers"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/servers/console"	
)

//короче говоря столкнулся с тем
//что строки докер шлет не на голясика
//ставит 8 байт 
//по этому это есть прослойка
//котоаря должна снять эти 8 байт

//че помню про сервер
type server struct{
	console *console.Console
	mu sync.Mutex
	wire io.ReadWriteCloser //провод к майну

	heard bool //ужеслушал
	ready bool
	stopping bool
}

//докер режет вывод на куски
//перед каждым 8 байт, в ласт 4 го длина
type pieces struct{
	from io.Reader
	left int64 //скок осталось от куска
}

var done = regexp.MustCompile(`Done \([0-9.,]+s\)`)

//==========================================================

//прочет без 8 байт
func (p *pieces) Read(text []byte)(int,error){
	for p.left == 0{
		var head [8]byte
		if _,err := io.ReadFull(p.from,head[:]); err != nil{return 0,err}
		p.left = int64(binary.BigEndian.Uint32(head[4:]))
 	}
	n,err := p.from.Read(text[:min(int64(len(text)),p.left)])
	p.left -= int64(n)

	return n,err
}

//сервер из памяти
func (r *Runner) server(id string) *server{
	s,_ := r.servers.LoadOrStore(id,&server{console:console.New()})
	return s.(*server)
}

//бросаю провод
func (s *server) hang(wire io.ReadWriteCloser){
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.wire == nil || wire != nil && wire != s.wire {return}
	_ = s.wire.Close()
	s.wire = nil
}

//слушаю
func (s *server) listen(wire io.ReadWriteCloser){
	defer s.hang(wire)
	rows := bufio.NewReader(&pieces{from:wire})
	for{
		text,_,err := rows.ReadLine()
		if err != nil {return}
		s.console.Write(string(text))
		if done.Match(text){s.mu.Lock(); s.ready = true; s.mu.Unlock()}
	}
}

//коннект к консоли
func (r *Runner) connect(ctx context.Context,id string,old bool)(*server,error){
	s := r.server(id)

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.wire != nil{return s,nil}
	wire,err := r.docker.attach(ctx,container(id),old && !s.heard)
	if err != nil{return nil,known(err)}
	s.wire,s.heard = wire,true
	go s.listen(wire)

	return s,nil
}

//смотреть консоль
func (r *Runner) Console(ctx context.Context,id string,after int64)(<-chan console.Line,error){
	if _,err := r.State(ctx,id); err != nil{return nil,err}

	return r.server(id).console.Watch(ctx,after),nil
}

//отправка
func (s *server) send(ctx context.Context,command string) error{
	s.mu.Lock()
	wire := s.wire
	s.mu.Unlock()
	if wire == nil{return servers.ErrNotRunning}

	stop := context.AfterFunc(ctx,func(){s.hang(wire)})
	defer stop()
	s.console.Write("> "+command)
	_,err := io.WriteString(wire,command+"\n")

	return err
}

//команда
func (r *Runner) Send(ctx context.Context,id,command string) error{
	state,err := r.State(ctx,id)
	if err != nil{return err}
	if state != servers.Running{return servers.ErrNotRunning}

	return r.server(id).send(ctx,command)
}

///новый запуск = все забываю
func (s *server) forget(){
	s.hang(nil)
	
	s.mu.Lock()
	defer s.mu.Unlock()

	s.ready,s.stopping = false,false
}

func (s *server) state(up bool,code int,age time.Duration) servers.State{
	s.mu.Lock()
	defer s.mu.Unlock()

	switch{
		case up && s.stopping:
		return servers.Stopping
		case up && (s.ready || age > startTime):
		return servers.Running
		case up:
		return servers.Starting
		case s.stopping:
		return servers.Stopped
		case (code == 0 || code == codeAsked) && (s.ready || !s.heard):
		return servers.Stopped
	}

	return servers.Crashed
}
