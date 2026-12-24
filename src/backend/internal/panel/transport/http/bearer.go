package httptransport

import(
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/auth"
)

//=================================================

//достает токен из заголовка Authorization: Bearer <токен>
func bearerToken(r *http.Request)(string,bool){
	scheme,token,_ := strings.Cut(r.Header.Get("Authorization")," ")
	if !strings.EqualFold(scheme,"Bearer") || token == ""{return "",false}
	
	return token,true
}

//отказ
func unauthorized(w http.ResponseWriter){
	w.Header().Set("WWW-Authenticate","Bearer")
	http.Error(w,"войдите заново",http.StatusUnauthorized)
}

//пускает дальше ток с действующим коротким
func requireLogin(sessions SessionStore,logger *slog.Logger,next http.Handler) http.Handler{
	return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		token,ok := bearerToken(r)
		if !ok{unauthorized(w);return}

		ctx,cancel := context.WithTimeout(r.Context(),5*time.Second)
		_,err := sessions.FindUser(ctx,auth.HashToken(token))
		cancel()
		if errors.Is(err,auth.ErrInvalidToken){unauthorized(w);return}
		if err != nil{
			logger.Error("проверка токена","error",err,"request_id",RequestID(r.Context()))
			http.Error(w,"не удалось проверить вход",http.StatusInternalServerError)
			return
		}
		next.ServeHTTP(w,r)
	})
}
