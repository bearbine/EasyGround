package httptransport

import(
	"context"
	"log/slog"
	"net/http"
)

//кто открывает пароли
//keeper.Client
type PasswordOpener interface{
	PasswordKey(ctx context.Context)([]byte,error)
	OpenPassword(ctx context.Context,device []byte,sealed string)(string,error)	
}

//запирашка
type passwordKeyResponse struct{
	Key []byte `json:"key"`
}

//===========================================

//отдаю запирашку
func givePasswordKey(passwords PasswordOpener,logger *slog.Logger) http.HandlerFunc{
	return func(w http.ResponseWriter,r *http.Request){
		key,err := passwords.PasswordKey(r.Context())
		if err != nil{
			logger.Error("ключ для паролей","error",err,"request_id",RequestID(r.Context()))
			http.Error(w,"не удалось получить ключ",http.StatusInternalServerError)
			return
		}
		writeJSON(w,r,logger,http.StatusOK,passwordKeyResponse{Key:key})
	}
}