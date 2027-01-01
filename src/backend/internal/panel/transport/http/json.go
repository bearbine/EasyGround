package httptransport

import (
	"mime"
	"net/http"
	"errors"
	"io"
	"log/slog"
	json "encoding/json/v2"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/auth"	
)

//=============================
//пропускаем запрос только с поддерживаемый типом внутренности
func requireJSON(next http.HandlerFunc) http.HandlerFunc{
	return func(w http.ResponseWriter,r *http.Request){
		mediaType,_,err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || mediaType != "application/json"{
			http.Error(w,"ожидается Content-Type application/json",http.StatusUnsupportedMediaType)
			return
		}

		next(w,r)
	}
}
//читаем ограниченное тело и строго разбираем один JSON 
func readJSON(w http.ResponseWriter,r *http.Request,dst any)bool{
	body,err := io.ReadAll(http.MaxBytesReader(w,r.Body,1024))
	if err != nil{
		var sizeErr *http.MaxBytesError
		if errors.As(err,&sizeErr){http.Error(w,"слишком большой запрос",http.StatusRequestEntityTooLarge);return false}
		http.Error(w,"не удалось прочитать тело запроса",http.StatusBadRequest)
		return false
	}

	if err := json.Unmarshal(body,dst,json.RejectUnknownMembers(true));
	err != nil{
		http.Error(w,"некоррект JSON",http.StatusBadRequest)
		return false
	}
	if currentProof(r.Context()).BodyHash != auth.HashBody(body){http.Error(w,"содержимое запроса изменено по дороге",http.StatusBadRequest); return false}

	return true
}

//отдает value клиенту как json
func writeJSON(w http.ResponseWriter,r *http.Request, logger *slog.Logger,status int,value any){
	body,err := json.Marshal(value)
	if err != nil{
		logger.Error("подготовка ответа","error",err,"request_id",RequestID(r.Context()))
		http.Error(w,"не удалось подготовить ответ",http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type","application/json")
	w.WriteHeader(status)
	if _,err := w.Write(body); err != nil{logger.Error("отправка ответа","error",err,"request_id",RequestID(r.Context()))}
}