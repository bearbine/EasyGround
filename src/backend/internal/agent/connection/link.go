package connection

import(
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/bearbine/EasyGround/src/backend/internal/agent/commands"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/servers"
	"github.com/bearbine/EasyGround/src/backend/internal/protocol"
)

const(
	silence = 30*time.Second//молчание
	aliveEvery = 10*time.Second//говорит что живой
	firstPause = time.Second//перезвонит за
	maxPause = 30*time.Second//дольше не ждет
	maxWork = 100 //скок дел за раз
)

//телефон
type Link struct{
	url string //дверь
	runner servers.Runner //кто делает
	http *http.Client
	inbox *commands.Inbox
	slots chan struct{} //занятые места
	logger *slog.Logger
}

//============================================================================

//новый телефон
func New(addr,hostID string,runner servers.Runner,transport http.RoundTripper,logger *slog.Logger) *Link{
	client := &http.Client{Transport:transport,CheckRedirect:func(*http.Request,[]*http.Request) error{return http.ErrUseLastResponse}}

	return &Link{url:"http://"+addr+"/agent/"+hostID,runner:runner,http:client,inbox:commands.NewInbox(),slots:make(chan struct{},maxWork),logger:logger}
}

//звоню пока агента не выключат
func (l *Link) Run(ctx context.Context){
	pause := firstPause

	for{
		started := time.Now()
		err := l.call(ctx)
		if ctx.Err() != nil{return}
		if time.Since(started) > maxPause{pause = firstPause}
		l.logger.Warn("нет связи с панелью","error",err,"retry",pause)

		select{
		case <-time.After(pause):
		case <-ctx.Done():
			return
		}
		pause = min(pause*2,maxPause)
	}
}

//один звонок от трубки до обрыва
func (l *Link) call(ctx context.Context) error{
	line,hang := context.WithCancel(ctx)
	defer hang()
	quiet := time.AfterFunc(silence,hang)
	defer quiet.Stop()

	r,err := http.NewRequestWithContext(line,http.MethodGet,l.url+"/commands",nil)
	if err != nil{return err}
	r.Header.Set(protocol.VersionHeader,strconv.Itoa(protocol.Version))
	response,err := l.http.Do(r)
	if err != nil{return err}
	defer func(){_ = response.Body.Close()}()
	if response.StatusCode != http.StatusOK{
		text,_ := io.ReadAll(io.LimitReader(response.Body,protocol.MaxMessage))
		return fmt.Errorf("панель отказала: %s",strings.TrimSpace(string(text)))
	}

	rows := bufio.NewScanner(response.Body)
	rows.Buffer(nil,protocol.MaxMessage)
	if !rows.Scan(){return errors.New("панель не поздоровалась")}
	var handshake protocol.Handshake
	if err := protocol.Read(rows.Bytes(),&handshake); err != nil{return err}
	heard := time.Now()
	l.logger.Info("панель на связи")
	go l.sayAlive(line)

	for rows.Scan(){
		quiet.Reset(silence)
		if len(rows.Bytes()) > 0{l.take(ctx,line,rows.Bytes(),handshake.Now.Add(time.Since(heard)))}
	}
	return errors.Join(errors.New("связь кончилась"),rows.Err())
}

//ЖИВЫОЙ
func (l *Link) sayAlive(line context.Context){
	tick := time.NewTicker(aliveEvery)
	defer tick.Stop()
	for{
		select{
		case <-tick.C:
			l.post(line,"/alive",nil)
		case <-line.Done():
			return
		}
	}
}