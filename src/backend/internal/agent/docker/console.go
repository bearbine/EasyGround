package docker

import(
	"bufio"
	"context"
	"encoding/binary"
	"io"
	"sync"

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
}

//докер режет вывод на куски
//перед каждым 8 байт, в ласт 4 го длина
type pieces struct{
	from io.Reader
	left int64 //скок осталось от куска
}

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
	}
}

//коннект к консоли
func (r *Runner) connect(ctx context.Context,id string)(*server,error){
	s := r.server(id)

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.wire != nil{return s,nil}
	wire,err := r.docker.attach(ctx,container(id),!s.heard)
	if err != nil{return nil,known(err)}
	s.wire,s.heard = wire,true
	go s.listen(wire)

	return s,nil
}

//смотреть консоль
func (r *Runner) Console(ctx context.Context,id string,after int64)(<-chan console.Line,error){
	state,err := r.State(ctx,id)
	if err != nil{return nil,err}
	s := r.server(id)
	if state == servers.Running{if s,err = r.connect(ctx,id); err != nil{return nil,err}}

	return s.console.Watch(ctx,after),nil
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
	s,err := r.connect(ctx,id)
	if err != nil{return err}

	return s.send(ctx,command)
}