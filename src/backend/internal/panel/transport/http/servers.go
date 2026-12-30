package httptransport

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/audit"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/servers"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/users"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/servers/watcher"
)

//игровые сервера
//postgres.ServerStore
type ServerStore interface{
	Create(ctx context.Context,actor audit.Actor,name,ownerID, hostID string, spec servers.Spec)(string,error)
	List(ctx context.Context,viewer users.User)([]servers.Server,error)
	Get(ctx context.Context,viewer users.User,id string)(servers.Server,error)
	SetWanted(ctx context.Context,actor audit.Actor,viewer users.User,id string,wanted servers.Wanted) error
	AddAction(ctx context.Context,actor audit.Actor,viewer users.User,id string,event audit.Event,what string)(servers.Server,error)
	SetSettings(ctx context.Context,actor audit.Actor,id,name string,spec servers.Spec) error
}

//вотчер
//watcher.Watcher
type ServerWatcher interface{
	Seen(id string)(watcher.Seen,bool)
	Wake(id string)
}

//че присылает админ
type createServerRequest struct{
	Name string `json:"name"`
	OwnerID string `json:"owner_id"`
	HostID string `json:"host_id"`
	Jar string `json:"jar"`
	Java int `json:"java"`
	Memory int `json:"memory"`
	Cores int `json:"cores"`
}

//че отдаю клиенту
type serverResponse struct{
	ID string `json:"id"`
	Name string `json:"name"`
	Owner string `json:"owner"`
	Host string `json:"host"`
	Port int `json:"port"`
	Jar string `json:"jar"`
	Java int `json:"java"`
	Memory int `json:"memory"`
	Cores int `json:"cores"`
	Wanted servers.Wanted `json:"wanted"` 
	State servers.State `json:"state"` 
	SeenAt *time.Time `json:"seen_at"`
	GaveUp bool `json:"gave_up"` 
	CreatedAt time.Time `json:"created_at"`	
}

//новые настройки
type settingsRequest struct{
	Name string `json:"name"`
	Jar string `json:"jar"`
	Java int `json:"java"`
	Memory int `json:"memory"`
	Cores int `json:"cores"`
}

//===========================================================================

//из базы в ответ
func newServerResponse(s servers.Server,w ServerWatcher) serverResponse{
	response := serverResponse{
		ID:s.ID,Name:s.Name,Owner:s.Owner,Host:s.Host,Port:s.Port,
		Jar:s.Jar,Java:s.Java,Memory:s.Memory,Cores:s.Cores,
		Wanted:s.Wanted,CreatedAt:s.CreatedAt,
	}
	//вотчер уже смотрел
	if seen,ok := w.Seen(s.ID); ok{response.State,response.SeenAt,response.GaveUp = seen.State,&seen.At,seen.GaveUp}

	return response
}

//список серверов
func listServers(store ServerStore,watcher ServerWatcher,logger *slog.Logger) http.HandlerFunc{
	return func(w http.ResponseWriter,r *http.Request){
		ctx,cancel := context.WithTimeout(r.Context(),3*time.Second)
		defer cancel()

		found,err := store.List(ctx,currentUser(r.Context()))
		if err != nil{
			logger.Error("список серверов","error",err,"request_id",RequestID(r.Context()))
			http.Error(w,"не удалось получить серверы",http.StatusInternalServerError)
			return
		}
		response := make([]serverResponse,0,len(found))
		for _,server := range found{response = append(response,newServerResponse(server,watcher))}
		
		writeJSON(w,r,logger,http.StatusOK,response)
	}
}

//получение сервера по ид
func getServer(store ServerStore,watcher ServerWatcher,logger *slog.Logger) http.HandlerFunc{
	return func(w http.ResponseWriter,r *http.Request){
		ctx,cancel := context.WithTimeout(r.Context(),3*time.Second)
		defer cancel()

		server,err := store.Get(ctx,currentUser(r.Context()),r.PathValue("id"))
		if errors.Is(err,servers.ErrNotFound){http.Error(w,"сервер не найден",http.StatusNotFound);return}
		if err != nil{
			logger.Error("получение сервера","error",err,"request_id",RequestID(r.Context()))
			http.Error(w,"не удалось получить сервер",http.StatusInternalServerError)
			return
		}
		writeJSON(w,r,logger,http.StatusOK,newServerResponse(server,watcher))
	}
}

//создание сервера
func createServer(store ServerStore,logger *slog.Logger) http.HandlerFunc{
	return func(w http.ResponseWriter,r *http.Request){
		var request createServerRequest
		if !readJSON(w,r,&request){return}
		spec := servers.Spec{Jar:request.Jar,Java:request.Java,Memory:request.Memory,Cores:request.Cores}
		if err := spec.Validate(); err != nil{http.Error(w,err.Error(),http.StatusBadRequest);return}

		ctx,cancel := context.WithTimeout(r.Context(),3*time.Second)
		defer cancel()
		id,err := store.Create(ctx,currentActor(r),request.Name,request.OwnerID,request.HostID,spec)
		for _,known := range []error{servers.ErrInvalidName,servers.ErrNoOwner,servers.ErrNoHost,servers.ErrNoPort}{
			if errors.Is(err,known){http.Error(w,known.Error(),http.StatusBadRequest);return}
		}
		if err != nil{
			logger.Error("создание сервера","error",err,"request_id",RequestID(r.Context()))
			http.Error(w,"не удалось создать сервер",http.StatusInternalServerError)
			return
		}

		writeJSON(w,r,logger,http.StatusCreated,map[string]string{"id":id})
	}
}

//кнопки
//записываю че хотят, бужу вотчера
//вотчер дальше сам уже
func pressServer(store ServerStore,watcher ServerWatcher, logger *slog.Logger,wanted servers.Wanted) http.HandlerFunc{
	return func(w http.ResponseWriter,r *http.Request){
		ctx,cancel := context.WithTimeout(r.Context(),3*time.Second)
		defer cancel()

		id := r.PathValue("id")
		err := store.SetWanted(ctx,currentActor(r),currentUser(r.Context()),id,wanted)
		if errors.Is(err,servers.ErrNotFound){http.Error(w,"сервер не найден",http.StatusNotFound);return}
		if err != nil{
			logger.Error("кнопка сервера","error",err,"request_id",RequestID(r.Context()))
			http.Error(w,"не удалось передать команду серверу",http.StatusInternalServerError)
			return
		}
		watcher.Wake(id)
		w.WriteHeader(http.StatusAccepted)//202
	}
}

//смена настроек
//если вкл то не подхватит
//только после рестарта
func changeSettings(store ServerStore,logger *slog.Logger) http.HandlerFunc{
	return func(w http.ResponseWriter,r *http.Request){
		var request settingsRequest
		if !readJSON(w,r,&request){return}
		spec := servers.Spec{Jar:request.Jar,Java:request.Java,Memory:request.Memory,Cores:request.Cores}
		if err := spec.Validate(); err != nil{http.Error(w,err.Error(),http.StatusBadRequest);return}

		ctx,cancel := context.WithTimeout(r.Context(),3*time.Second)
		defer cancel()
		err := store.SetSettings(ctx,currentActor(r),r.PathValue("id"),request.Name,spec)
		switch{
		case errors.Is(err,servers.ErrInvalidName):
			http.Error(w,servers.ErrInvalidName.Error(),http.StatusBadRequest)
		case errors.Is(err,servers.ErrNotFound):
			http.Error(w,"сервер не найден",http.StatusNotFound)
		case err != nil://база сломалась
			logger.Error("настройки сервера","error",err,"request_id",RequestID(r.Context()))
			http.Error(w,"не удалось сохранить настройки",http.StatusInternalServerError)
		default://сохранил
			w.WriteHeader(http.StatusNoContent)
		}
	}
}