package httptransport

import(
	"context"
	"log/slog"
	"net/http"
	"net/netip"
	"time"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/audit"
)

//чтение аудита
type AuditReader interface{List(ctx context.Context,limit int,offset int)([]audit.Entry,error)}
//внутри апи
type auditResponse struct{
	ID int64 `json:"id"` //номер записи
	CreatedAt time.Time `json:"created_at"` //когда
	Event audit.Event `json:"event"` //что случилось
	Success bool `json:"success"` //удалось или отказ
	Username string `json:"username"` //кто, пусто = неизвестное имя
	Addr netip.Addr `json:"addr"` //откуда
	Target string `json:"target"` //над кем или чем, пусто у входов
}

//============================================

//записи аудита по страницам
func listAudit(store AuditReader,logger *slog.Logger) http.HandlerFunc{
	return func(w http.ResponseWriter,r *http.Request){
		limit,offset,err := parsePagination(r.URL.RawQuery)
		if err != nil{http.Error(w,"некорректные параметры страницы",http.StatusBadRequest);return}

		ctx,cancel := context.WithTimeout(r.Context(),3*time.Second)
		defer cancel()

		list,err := store.List(ctx,limit,offset)
		if err != nil{
			logger.Error("чтение аудита","error",err,"request_id",RequestID(r.Context()))
			http.Error(w,"не удалось получить аудит",http.StatusInternalServerError)
			return
		}

		response := make([]auditResponse,0,len(list))
		for _,entry := range list{
			response = append(response,auditResponse{entry.ID,entry.CreatedAt,entry.Event,entry.Success,entry.Username,entry.Addr,entry.Target})
		}
		
		writeJSON(w,r,logger,http.StatusOK,response)
	}
}