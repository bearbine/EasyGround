package httptransport

import(
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"
	"strconv"
	"fmt"
	"strings"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/servers"	
	"github.com/bearbine/EasyGround/src/backend/internal/panel/auth"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/audit"
)

const(
	recheckEvery = 30*time.Second 
	slowViewer = 10*time.Second 
)

//че присылает клиент
type commandRequest struct{
	Command string `json:"command"`
}

//===========================================================

//команда в консоль
func sendCommand(store ServerStore,watcher ServerWatcher,runner func(hostID string) servers.Runner,logger *slog.Logger) http.HandlerFunc{
	return func(w http.ResponseWriter,r *http.Request){
		var request commandRequest
		if !readJSON(w,r,&request){return}
		command,err := servers.CheckCommand(request.Command)
		if err != nil{http.Error(w,err.Error(),http.StatusBadRequest);return}
		if strings.TrimPrefix(command,"/") == "stop" {pressServer(store,watcher,logger,servers.WantStopped)(w,r);return}

		ctx,cancel := context.WithTimeout(r.Context(),5*time.Second)
		defer cancel()
		server,err := store.AddAction(ctx,currentActor(r),currentUser(r.Context()),r.PathValue("id"),audit.ServerCommand,command)
		if errors.Is(err,servers.ErrNotFound){http.Error(w,"сервер не найден",http.StatusNotFound);return}
		if err == nil{err = runner(server.HostID).Send(ctx,server.ID,command)}
		if err != nil{runnerDenied(w,r,err,logger);return}
		w.WriteHeader(http.StatusNoContent)
	}
}

//раннер отказал
func runnerDenied(w http.ResponseWriter,r *http.Request,err error,logger *slog.Logger){
	switch{
	case errors.Is(err,servers.ErrNotRunning),errors.Is(err,servers.ErrRunning)://выключен или наоборот работает
		http.Error(w,err.Error(),http.StatusConflict)
	case errors.Is(err,servers.ErrNotFound)://ни разу не запускали
		http.Error(w,"сервер еще не создан на пк, нажми start",http.StatusConflict)
	case errors.Is(err,servers.ErrOffline)://пк без связи
		http.Error(w,err.Error(),http.StatusServiceUnavailable)
	case errors.Is(err,servers.ErrNoFolder),errors.Is(err,servers.ErrNoFile)://нет такой папки или файла
		http.Error(w,err.Error(),http.StatusNotFound)
	case errors.Is(err,servers.ErrBadFile)://хеш не СОШЕЛСЯ
		http.Error(w,err.Error(),http.StatusBadRequest)
	default:
		logger.Error("раннер отказал","error",err,"request_id",RequestID(r.Context()))
		http.Error(w,"не удалось связаться с сервером",http.StatusInternalServerError)
	}
}


//смотреть консоль
//ответ не кончается, пока вьюер тут
func watchConsole(store ServerStore,sessions SessionStore,runner func(hostID string) servers.Runner,closing context.Context,logger *slog.Logger) http.HandlerFunc{
	return func(w http.ResponseWriter,r *http.Request){
		//твой ли сервер
		server,err := store.Get(r.Context(),currentUser(r.Context()),r.PathValue("id"))
		if errors.Is(err,servers.ErrNotFound){http.Error(w,"сервер не найден",http.StatusNotFound);return}
		if err != nil{runnerDenied(w,r,err,logger);return}

		//включаю консоль
		ctx,cancel := context.WithCancel(r.Context())
		defer cancel()
		after,_ := strconv.ParseInt(r.Header.Get("Last-Event-ID"),10,64)
		lines,err := runner(server.HostID).Console(ctx,server.ID,after)
		if err != nil{runnerDenied(w,r,err,logger);return}

		control := http.NewResponseController(w)
		_ = control.SetReadDeadline(time.Time{})
		w.Header().Set("Content-Type","text/event-stream; charset=utf-8")
		w.Header().Set("Cache-Control","no-store")

		token,_ := headerToken(r)
		recheck := time.NewTicker(recheckEvery)
		defer recheck.Stop()
		text := ": консоль открыта\n\n"
		for{
			//шлю что есть
			_ = control.SetWriteDeadline(time.Now().Add(slowViewer))
			if _,err := fmt.Fprint(w,text); err != nil{return}
			if err := control.Flush(); err != nil{return}

			//жду что будет дальше
			select{
			case line,ok := <-lines://написал строку
				if !ok{return}
				text = fmt.Sprintf("id: %d\ndata: %s\n\n",line.N,line.Text)
			case <-recheck.C://вышел, отключили, токен кончился = закрываю
				if _,err := sessions.FindUser(ctx,auth.HashToken(token)); err != nil{return}
				text = ": живой\n\n"
			case <-closing.Done()://панель выключают
				return
			}
		}
	}
}

