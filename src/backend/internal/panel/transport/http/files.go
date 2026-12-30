package httptransport

import(
	"cmp"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"
	"strconv"
	"io"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/servers"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/audit"
)

//тут тема такая
//что зависит
//на самом деле это пока что тестовый вариант
//в будущем будет сделан более адекватнее
const downloadTime = time.Hour 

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

//скачать файл
//панель его не хранит
//льет сразу клиенту
func getFile(store ServerStore,runner func(hostID string) servers.Runner,logger *slog.Logger) http.HandlerFunc{
	return func(w http.ResponseWriter,r *http.Request){
		path := r.PathValue("path")
		if err := servers.CheckPath(path); err != nil{http.Error(w,err.Error(),http.StatusBadRequest);return}

		control := http.NewResponseController(w)
		_ = control.SetReadDeadline(time.Time{})
		_ = control.SetWriteDeadline(time.Now().Add(downloadTime))

		server,err := store.AddAction(r.Context(),currentActor(r),currentUser(r.Context()),r.PathValue("id"),audit.FileGet,path)
		if errors.Is(err,servers.ErrNotFound){http.Error(w,"сервер не найден",http.StatusNotFound);return}
		var file servers.Content
		if err == nil{file,err = runner(server.HostID).Get(r.Context(),server.ID,path)}
		if err != nil{runnerDenied(w,r,err,logger);return}
		defer func(){_ = file.Close()}()

		//размер вперед
		//по нему клиент поймет
		//что файл целый
		w.Header().Set("Content-Type","application/octet-stream")
		w.Header().Set("Content-Length",strconv.FormatInt(file.Size,10))
		if _,err := io.Copy(w,file); err != nil{logger.Warn("файл не докачан","error",err,"request_id",RequestID(r.Context()))}
	}
}