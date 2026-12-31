package connection

import(
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"time"
	json "encoding/json/v2"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/servers"
	"github.com/bearbine/EasyGround/src/backend/internal/protocol"
)

const(
	commandTime = 30*time.Second //скок даю раннеру на команду
	answerTime = 10*time.Second //скок шлю ответ
)

var errBusy = errors.New("агент занят")



//======================================================================

//пришла команда
func (l *Link) take(ctx,line context.Context,text []byte,now time.Time){
	var c protocol.Command
	err := protocol.Read(text,&c)
	if err == nil{err = l.inbox.Take(c,now)}
	if err == nil{
		select{
		case l.slots <- struct{}{}:
			go func(){
				defer func(){<-l.slots}()
				
				switch c.Do{
				case protocol.Console:
					l.stream(line,c)
				case protocol.Get:
					l.sendFile(line,c)
				case protocol.Put:
					l.answer(line,protocol.NewAnswer(c.ID,"",l.takeFile(line,c)))
				
				default:
					l.execute(ctx,c)
				}
			}()
			return
		default:
			err = errBusy
		}
	}
	l.logger.Warn("команда не принята","error",err)
	if c.ID != ""{l.answer(line,protocol.NewAnswer(c.ID,"",err))}
}

//делаю команду и отвечаю
func (l *Link) execute(ctx context.Context,c protocol.Command){
	work,cancel := context.WithTimeout(ctx,commandTime)
	defer cancel()

	var state servers.State
	var err error
	var files []servers.File

	switch c.Do{
	case protocol.Create:
		err = l.runner.Create(work,c.Server,c.Port,*c.Spec)
	case protocol.Start:
		err = l.runner.Start(work,c.Server)
	case protocol.Stop:
		err = l.runner.Stop(work,c.Server)
	case protocol.Delete:
		err = l.runner.Delete(work,c.Server)
	case protocol.State:
		state,err = l.runner.State(work,c.Server)
	case protocol.Send:
		err = l.runner.Send(work,c.Server,c.Text)
	case protocol.List:
		files,err = l.runner.List(work,c.Server,c.Path)
	case protocol.DeleteFile:
		err = l.runner.DeleteFile(work,c.Server,c.Path)	
	}
	answer := protocol.NewAnswer(c.ID,state,err)
	answer.Files = files
	l.answer(ctx,answer)
}

//лью консоль
func (l *Link) stream(line context.Context,c protocol.Command){
	view,cancel := context.WithCancel(line)
	defer cancel()
	lines,err := l.runner.Console(view,c.Server,c.After)
	if err != nil{l.answer(line,protocol.NewAnswer(c.ID,"",err));return}

	body,out := io.Pipe()
	defer func(){_ = body.Close()}()
	go func(){
		defer func(){_ = out.Close()}()
		for row := range lines{
			text,err := json.Marshal(protocol.Line(row))
			if err != nil{return}
			if _,err := out.Write(append(text,'\n')); err != nil{return}
		}
	}()
	l.post(view,"/streams/"+c.ID,body)	
}

//шлю ответ
func (l *Link) answer(ctx context.Context,a protocol.Answer){
	ctx,cancel := context.WithTimeout(ctx,answerTime)
	defer cancel()
	text,err := json.Marshal(a)
	if err != nil{l.logger.Error("ответ панели","error",err);return}
	l.post(ctx,"/answers",bytes.NewReader(text))
}

//пост запрос
func (l *Link) post(ctx context.Context,path string,body io.Reader){
	r,err := http.NewRequestWithContext(ctx,http.MethodPost,l.url+path,body)
	if err != nil{l.logger.Error("запрос панели","error",err); return}
	if file,ok := body.(servers.Content); ok{
		r.ContentLength = file.Size
		if file.Size == 0{r.Body = http.NoBody}
	}

	response,err := l.http.Do(r)
	if err == nil{
		_ = response.Body.Close()
		if response.StatusCode == http.StatusNoContent{return}
		err = errors.New(response.Status)
	}
	if ctx.Err() == nil{l.logger.Warn("панель не приняла","path",path,"error",err)}
}

//шлю файл
func (l *Link) sendFile(line context.Context,c protocol.Command){
	file,err := l.runner.Get(line,c.Server,c.Path)
	if err != nil{l.answer(line,protocol.NewAnswer(c.ID,"",err));return}
	defer func(){_ = file.Close()}()

	l.post(line,"/files/"+c.ID,file)
}

//забираю файл
//от панели
func (l *Link) takeFile(line context.Context,c protocol.Command) error{
	r,err := http.NewRequestWithContext(line,http.MethodGet,l.url+"/files/"+c.ID,nil)
	if err != nil{return err}
	response,err := l.http.Do(r)
	if err != nil{return err}
	defer func(){_ = response.Body.Close()}()
	if response.StatusCode != http.StatusOK{return errors.New(response.Status)}
	file := servers.Content{Reader:response.Body,Closer:response.Body,Size:response.ContentLength}

	return l.runner.Put(line,c.Server,c.Path,c.Hash,file)
}