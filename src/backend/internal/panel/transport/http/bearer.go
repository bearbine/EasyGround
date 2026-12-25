package httptransport

import(
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/auth"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/users"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/audit"
)

type userKey struct{} //ключ юзера в контексте
//=================================================

//достает токен из заголовка Authorization: Bearer <токен>
func bearerToken(r *http.Request)(string,bool){
	scheme,token,_ := strings.Cut(r.Header.Get("Authorization")," ")
	if !strings.EqualFold(scheme,"Bearer") || token == ""{return "",false}
	
	return token,true
}

//кто вошел
func currentUser(ctx context.Context) users.User{
	user,_ := ctx.Value(userKey{}).(users.User)
	return user
}

//кто и откуда
func currentActor(r *http.Request) audit.Actor{
	user := currentUser(r.Context())
	addr,_ := clientAddr(r)

	return audit.Actor{ID:user.ID,Username:user.Username,Addr:addr}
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
		user,err := sessions.FindUser(ctx,auth.HashToken(token))
		cancel()
		if errors.Is(err,auth.ErrInvalidToken){unauthorized(w);return}
		if err != nil{
			logger.Error("проверка токена","error",err,"request_id",RequestID(r.Context()))
			http.Error(w,"не удалось проверить вход",http.StatusInternalServerError)
			return
		}
		next.ServeHTTP(w,r.WithContext(context.WithValue(r.Context(),userKey{},user)))
	})
}

//пускаю дальше ток админа
func requireAdmin(next http.Handler) http.Handler{
	return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		if currentUser(r.Context()).Role != users.RoleAdmin{http.Error(w,"недостаточно прав",http.StatusForbidden);return}
		next.ServeHTTP(w,r)
	})
}

//с темп паролем не пускаю
//надо поставить свой
func requireOwnPassword(next http.Handler) http.Handler{
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request){
		if currentUser(r.Context()).TempPasswordUntil != nil{http.Error(w,"сначала смените пароль",http.StatusForbidden);return}
		next.ServeHTTP(w,r)
	})
}
