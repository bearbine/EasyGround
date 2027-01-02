package agenttransport

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/hosts"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/servers/remote"
	"github.com/bearbine/EasyGround/src/backend/internal/protocol"
	"github.com/bearbine/EasyGround/src/backend/internal/spamlog"
)

const(
	aliveEvery = 10*time.Second//говорю агенту что живой
	slowAgent = 10*time.Second //скок жду пока заберет строку
)

type HostStore interface{Get(ctx context.Context,id string)(hosts.Host,error)}

//подписывает команды
//keeper.Client
type CommandSigner interface{SignCommand(ctx context.Context, host,call string, text []byte)([]byte,error)}

var refused spamlog.Log
//===================================================

//агент сказал что живой
func takeAlive(hub *remote.Hub) http.HandlerFunc{
	return func(w http.ResponseWriter,r *http.Request){
		hub.Alive(r.PathValue("host"))
		w.WriteHeader(http.StatusNoContent)
	}
}

//ответ агента
func takeAnswer(hub *remote.Hub,logger *slog.Logger) http.HandlerFunc{
	return func(w http.ResponseWriter,r *http.Request){
		text,err := io.ReadAll(http.MaxBytesReader(w,r.Body,protocol.MaxAnswer))
		var answer protocol.Answer
		if err == nil{err = protocol.Read(text,&answer)}
		if err == nil{err = hub.Answer(r.PathValue("host"),answer)}
		finish(w,r,err,logger)
	}
}

//агент льет консоль
func takeStream(hub *remote.Hub,logger *slog.Logger) http.HandlerFunc{
	return func(w http.ResponseWriter,r *http.Request){
		control := http.NewResponseController(w)
		_ = control.SetReadDeadline(time.Time{})
		_ = control.SetWriteDeadline(time.Time{})
		hang := func(){_ = control.SetReadDeadline(time.Now())}
		finish(w,r,hub.Stream(r.PathValue("host"),r.PathValue("id"),r.Body,hang),logger)
	}
}

//говорю агенту взял или нет
//что не так пишу ток себе в лог
func finish(w http.ResponseWriter,r *http.Request,err error,logger *slog.Logger){
	if err == nil{w.WriteHeader(http.StatusNoContent);return}
	refused.Warn(logger,"запрос агента не принят","host",r.PathValue("host"),"error",err)
	http.Error(w,"не принято",http.StatusBadRequest)
}

//дверь для агентов
func NewHandler(hub *remote.Hub,store HostStore,signer CommandSigner,closing context.Context,logger *slog.Logger) http.Handler{
	mux := http.NewServeMux()
	mux.HandleFunc("GET /agent/{host}/commands",sendCommands(hub,store,signer,closing,logger))//команды агенту
	mux.HandleFunc("POST /agent/{host}/alive",takeAlive(hub))//я живой
	mux.HandleFunc("POST /agent/{host}/answers",takeAnswer(hub,logger))//ответы
	mux.HandleFunc("POST /agent/{host}/streams/{id}",takeStream(hub,logger))//консоль
	mux.HandleFunc("POST /agent/{host}/files/{id}",takeFile(hub,logger))//файл от агента POST
	mux.HandleFunc("GET /agent/{host}/files/{id}",giveFile(hub,logger))//файл для агента GET

	return mux
}

//агент позвонил, держу ответ открытым и шлю строки
func sendCommands(hub *remote.Hub,store HostStore,signer CommandSigner,closing context.Context,logger *slog.Logger) http.HandlerFunc{
	return func(w http.ResponseWriter,r *http.Request){
		hostID := r.PathValue("host")
		if !welcome(w,r,store,logger){return}

		commands,alive,leave := hub.Join(hostID)
		defer leave()
		logger.Info("агент на связи","host",hostID)
		defer logger.Info("агент пропал","host",hostID)

		control := http.NewResponseController(w)
		_ = control.SetReadDeadline(time.Time{})
		tick := time.NewTicker(aliveEvery)
		defer tick.Stop()

		signed := func(message any)([]byte,error){
			text,err := json.Marshal(message)
			if err != nil{return nil,err}
			sign,err := signer.SignCommand(r.Context(),hostID,r.Header.Get(protocol.CallHeader),text)

			return protocol.AddSign(sign,text),err
		}
		text,err := signed(protocol.Handshake{Version: protocol.Version,Now: time.Now()})

		for err == nil{
			_ = control.SetWriteDeadline(time.Now().Add(slowAgent))
			if _,err := w.Write(append(text,'\n')); err != nil{return}
			if err := control.Flush(); err != nil{return}

			select{
			case command := <-commands:
				text,err = signed(command)
			case <-tick.C:
				text = nil
			case <-alive.Done():
				return
			case <-r.Context().Done():
				return
			case <-closing.Done():
				return
			}
		}
		logger.Error("команда агенту","host",hostID,"error",err)
	}
}

//пускать ли агента
func welcome(w http.ResponseWriter,r *http.Request,store HostStore,logger *slog.Logger) bool{
	if r.Header.Get(protocol.VersionHeader) != strconv.Itoa(protocol.Version){
		http.Error(w,fmt.Sprintf("у панели версия %d, обнови агента",protocol.Version),http.StatusBadRequest)
		return false
	}

	ctx,cancel := context.WithTimeout(r.Context(),3*time.Second)
	defer cancel()
	_,err := store.Get(ctx,r.PathValue("host"))
	if errors.Is(err,hosts.ErrNotFound) || errors.Is(err,hosts.ErrInvalidID){http.Error(w,"такого пк нет",http.StatusNotFound);return false}
	if err != nil{
		logger.Error("агент звонит","error",err)
		http.Error(w,"не удалось проверить пк",http.StatusInternalServerError)
		return false
	}

	return true
}

//агент шлет файл
func takeFile(hub *remote.Hub,logger *slog.Logger) http.HandlerFunc{
	return func(w http.ResponseWriter,r *http.Request){
		control := http.NewResponseController(w)
		_ = control.SetReadDeadline(time.Time{})
		_ = control.SetWriteDeadline(time.Time{})
		hang := func(){_ = control.SetReadDeadline(time.Now())}
		finish(w,r,hub.File(r.PathValue("host"),r.PathValue("id"),r.Body,r.ContentLength,hang),logger)
	}
}

//агент забирает файл
func giveFile(hub *remote.Hub,logger *slog.Logger) http.HandlerFunc{
	return func(w http.ResponseWriter, r *http.Request){
		file,err := hub.Upload(r.PathValue("host"),r.PathValue("id"))
		if err != nil{finish(w,r,err,logger); return}

		_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})
		w.Header().Set("Content-Length",strconv.FormatInt(file.Size,10))
		if _,err := io.Copy(w,file); err != nil{logger.Warn("файл не дошел до агента","host",r.PathValue("host"),"error",err)}
	}
}
