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
)

//игровые сервера
//postgres.ServerStore
type ServerStore interface{
	Create(ctx context.Context,actor audit.Actor,name,ownerID, hostID string, spec servers.Spec)(string,error)
	List(ctx context.Context,viewer users.User)([]servers.Server,error)
	Get(ctx context.Context,viewer users.User,id string)(servers.Server,error)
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
	CreatedAt time.Time `json:"created_at"`	
}

//===========================================================================

//из базы в ответ
func newServerResponse(s servers.Server) serverResponse{return serverResponse{s.ID,s.Name,s.Owner,s.Host,s.Port,s.Jar,s.Java,s.Memory,s.Cores,s.CreatedAt}}

//список серверов
func listServers(store ServerStore,logger *slog.Logger) http.HandlerFunc{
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
		for _,server := range found{response = append(response,newServerResponse(server))}
		
		writeJSON(w,r,logger,http.StatusOK,response)
	}
}

//получение сервера по ид
func getServer(store ServerStore,logger *slog.Logger) http.HandlerFunc{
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
		writeJSON(w,r,logger,http.StatusOK,newServerResponse(server))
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