package remote

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/servers"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/servers/console"
	"github.com/bearbine/EasyGround/src/backend/internal/protocol"
)

//ждут отправки
const queueSize = 100

//агент молчит дольше = пропал
const silence = 30*time.Second

//агент ответил на то, что я не спрашивал
var ErrUnknown = errors.New("такой команды не было")

//агент на связи
type link struct{
	commands chan protocol.Command //что послать
	alive context.Context //не = агент пропал
	hang context.CancelFunc //положить трубу
	quiet *time.Timer //кончился = слишком долго молчал
}

//кто послал команду и ждет ответа
type waiter struct{
	hostID string //кому послал
	answer chan protocol.Answer
	link context.Context //связь по которой послал
	lines chan console.Line //ток у консоли
	view context.Context //ток у консоли и файла, не = вьюер ушел
	upload *servers.Content //ток у заливки
	file *servers.Content //ток у файла
}

//хаб
type Hub struct{
	mu sync.Mutex
	links map[string]*link
	waiters map[string]*waiter
}

//===============================================

//новый хаб
func NewHub() *Hub{return &Hub{links:make(map[string]*link),waiters:make(map[string]*waiter)}}

//агент дозвонился а старая связь висит
//старую отрезаем, новую открываем
func (h *Hub) Join(hostID string)(commands <-chan protocol.Command,alive context.Context, leave func()){
	l := &link{commands:make(chan protocol.Command,queueSize)}
	l.alive,l.hang = context.WithCancel(context.Background())
	l.quiet = time.AfterFunc(silence,l.hang)

	h.mu.Lock()
	defer h.mu.Unlock()
	if old := h.links[hostID]; old != nil{old.hang()}
	h.links[hostID] = l

	return l.commands,l.alive,func(){
		l.hang()
		l.quiet.Stop()
		h.mu.Lock()
		defer h.mu.Unlock()

		if h.links[hostID] == l{delete(h.links,hostID)}
	}
}


//посылаю команду и жду ответ
//нет связи, оборвалась или вышло время = ErrOffline
func (h *Hub) ask(ctx context.Context,c protocol.Command,w *waiter)(protocol.Answer,error){
	h.mu.Lock()
	l := h.links[w.hostID]
	if l != nil{w.link = l.alive; h.waiters[c.ID] = w}
	h.mu.Unlock()
	if l == nil{return protocol.Answer{},servers.ErrOffline}
	defer h.take(w.hostID,c.ID)

	select{
	case l.commands <- c:
	default:
		return protocol.Answer{},servers.ErrOffline
	}

	select{
	case a := <-w.answer:
		return a,a.Err()
	case <-l.alive.Done():
		return protocol.Answer{},servers.ErrOffline
	case <-ctx.Done():
		return protocol.Answer{},fmt.Errorf("%w: %w",servers.ErrOffline,ctx.Err())
	}
}

//ищу кто ждет ответ 
func (h *Hub) take(hostID,id string) *waiter{
	h.mu.Lock()
	defer h.mu.Unlock()
	w := h.waiters[id]
	if w == nil || w.hostID != hostID{return nil}
	delete(h.waiters,id)

	return w
}

//пришел ответ от агента
func (h *Hub) Answer(hostID string,a protocol.Answer) error{
	w := h.take(hostID,a.ID)
	if w == nil{return ErrUnknown}
	w.answer <- a

	return nil
}

//агент льет консоль, отдаю строки вьюеру
//вьюер ушел или пк пропал = hang
//а то на тихом серве висел бы вечно
func (h *Hub) Stream(hostID,id string,body io.Reader,hang func()) error{
	w := h.take(hostID,id)
	if w == nil || w.lines == nil{return ErrUnknown}
	defer close(w.lines)
	defer context.AfterFunc(w.view,hang)()
	defer context.AfterFunc(w.link,hang)()
	w.answer <- protocol.Answer{ID:id}

	rows := bufio.NewScanner(body)
	rows.Buffer(nil,protocol.MaxMessage)
	for rows.Scan(){
		var line protocol.Line
		if err := protocol.Read(rows.Bytes(),&line); err != nil{return err}
		select{
		case w.lines <- console.Line{N:line.N,Text:console.Clean(line.Text)}:
		case <-w.view.Done():
			return nil
		}
	}
	if w.view.Err() != nil || w.link.Err() != nil{return nil}

	return rows.Err()
}

//агент сказал что живой
//тишину считаю заново
func (h *Hub) Alive(hostID string){
	h.mu.Lock()
	defer h.mu.Unlock()
	if l := h.links[hostID]; l != nil{l.quiet.Reset(silence)}
}

//агент шлет файл
//отдаю тому кто просит
func (h *Hub) File(hostID,id string,body io.Reader,size int64,hang func()) error{
	w := h.take(hostID,id)
	if w == nil || w.file == nil || size < 0{return ErrUnknown}

	reader,writer := io.Pipe()
	//вьюер ушел или пк пропал
	cut := func(){
		hang()
		_ = writer.CloseWithError(servers.ErrOffline)
	}
	defer context.AfterFunc(w.view,cut)()
	defer context.AfterFunc(w.link,cut)()
	*w.file = servers.Content{Reader:reader,Closer:reader,Size:size}
	w.answer <- protocol.Answer{ID:id}

	_,err := io.Copy(writer,body)
	_ = writer.CloseWithError(err)
	if w.view.Err() != nil || w.link.Err() != nil{return nil}

	return err
}

//агент пришел за файлом
func (h *Hub) Upload(hostID,id string)(servers.Content,error){

	h.mu.Lock()
	defer h.mu.Unlock()

	w := h.waiters[id]
	if w == nil || w.hostID != hostID || w.upload == nil {return servers.Content{},ErrUnknown}
	file := *w.upload
	w.upload = nil

	return file,nil
}