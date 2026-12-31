package remote

import(
	"crypto/rand"
	"time"
	"context"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/servers"
	"github.com/bearbine/EasyGround/src/backend/internal/protocol"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/servers/console"
)

//дольше ответ не жду
const answerTime = 10*time.Second

//раннер для серверов на другом пк
type Runner struct{
	hub *Hub
	hostID string
}

//раннер для пк
func (h *Hub) Runner(hostID string) servers.Runner{return Runner{h,hostID}}
//==========================================

//подготовить серв или обновить настройки
func (r Runner) Create(ctx context.Context,id string,port int,spec servers.Spec) error{
	_,err := r.do(ctx,protocol.Command{Do:protocol.Create,Server:id,Port:port,Spec:&spec})
	return err
}

//врубить
func (r Runner) Start(ctx context.Context,id string) error{
	_,err := r.do(ctx,protocol.Command{Do:protocol.Start,Server:id})
	return err
}

//вырубить
func (r Runner) Stop(ctx context.Context,id string) error{
	_,err := r.do(ctx,protocol.Command{Do:protocol.Stop,Server:id})
	return err
}

//удалить
func (r Runner) Delete(ctx context.Context,id string) error{
	_,err := r.do(ctx,protocol.Command{Do:protocol.Delete,Server:id})
	return err
}

//че щас с сервом
func (r Runner) State(ctx context.Context,id string)(servers.State,error){
	a,err := r.do(ctx,protocol.Command{Do:protocol.State,Server:id})
	return a.State,err
}

//команда
func (r Runner) Send(ctx context.Context,id,command string) error{
	_,err := r.do(ctx,protocol.Command{Do:protocol.Send,Server:id,Text:command})
	return err
}

//шлю команду и жду ответ
//актив она ровно скок я жду
func (r Runner) do(ctx context.Context,c protocol.Command)(protocol.Answer,error){
	ctx,cancel := context.WithTimeout(ctx,answerTime)
	defer cancel()

	return r.hub.ask(ctx,stamp(ctx,c),&waiter{hostID:r.hostID,answer:make(chan protocol.Answer,1)})
}

//штамп
func stamp(ctx context.Context,c protocol.Command) protocol.Command{
	c.ID = rand.Text()
	c.Until,_ = ctx.Deadline()

	return c
}

//консоль
func (r Runner) Console(ctx context.Context,id string,after int64)(<-chan console.Line,error){
	wait,cancel := context.WithTimeout(ctx,answerTime)
	defer cancel()

	c := stamp(wait,protocol.Command{Do:protocol.Console,Server:id,After:after})
	w := &waiter{hostID:r.hostID,answer:make(chan protocol.Answer,1),lines:make(chan console.Line),view:ctx}
	if _,err := r.hub.ask(wait,c,w); err != nil{return nil,err}

	return w.lines,nil
}

//че в папке
func (r Runner) List(ctx context.Context, id,path string)([]servers.File,error){
	a,err := r.do(ctx,protocol.Command{Do:protocol.List,Server:id,Path:path})
	for i := range a.Files{a.Files[i].Name = console.Clean(a.Files[i].Name)}

	return a.Files,err
}

//скачать файл
func (r Runner) Get(ctx context.Context,id,path string)(servers.Content,error){
	wait,cancel := context.WithTimeout(ctx,answerTime)
	defer cancel()

	c := stamp(wait,protocol.Command{Do:protocol.Get,Server:id,Path:path})
	w := &waiter{hostID:r.hostID,answer:make(chan protocol.Answer,1),view:ctx,file:&servers.Content{}}
	if _,err := r.hub.ask(wait,c,w); err != nil{return servers.Content{},err}
	if w.file.Reader == nil{return servers.Content{},protocol.ErrBadMessage}//сказал ок, а файла не дал

	return *w.file,nil
}

//залить файл
//агент сам приходит
func (r Runner) Put(ctx context.Context,id,path,hash string,file servers.Content) error{
	wait,cancel := context.WithTimeout(ctx,answerTime)
	defer cancel()

	c := stamp(wait,protocol.Command{Do:protocol.Put,Server:id,Path:path,Hash:hash})
	w := &waiter{hostID:r.hostID,answer:make(chan protocol.Answer,1),upload:&file}
	_,err := r.hub.ask(ctx,c,w)

	return err
}

//файл в корзину
func (r Runner) DeleteFile(ctx context.Context,id,path string) error{
	_,err := r.do(ctx,protocol.Command{Do:protocol.DeleteFile,Server:id,Path:path})
	return err
}