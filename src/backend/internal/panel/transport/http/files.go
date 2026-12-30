package httptransport

import(
	"cmp"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/servers"
)

//===================================

//че в папке
func listFiles(store ServerStore,runner func(hostID string) servers.Runner,logger *slog.Logger) http.HandlerFunc{
	return func(w http.ResponseWriter,r *http.Request){
		path := cmp.Or(r.PathValue("path"),".")
		//пусто = папка
		if err := servers.CheckPath(path); err != nil{http.Error(w,err.Error(),http.StatusBadRequest);return}

		ctx,cancel := context.WithTimeout(r.Context(),5*time.Second)
		defer cancel()
		server,err := store.Get(ctx,currentUser(r.Context()),r.PathValue("id"))
		if errors.Is(err,servers.ErrNotFound){http.Error(w,"сервер не найден",http.StatusNotFound);return}
		var files []servers.File
		if err == nil{files,err = runner(server.HostID).List(ctx,server.ID,path)}
		if err != nil{runnerDenied(w,r,err,logger);return}

		writeJSON(w,r,logger,http.StatusOK,files)
	}
}