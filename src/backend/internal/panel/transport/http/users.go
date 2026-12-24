package httptransport

import(
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/users"
)

//учетки панели
//postgres.UserStore
type UserStore interface{
	List(ctx context.Context)([]users.User,error)
}

//что видно об учетке в апишке
type userResponse struct{
	ID string `json:"id"` //UUID
	Username string `json:"username"` //юзер
	Role users.Role `json:"role"` //admin или user
	CreatedAt time.Time `json:"created_at"` //когда создана учетка
	DisabledAt *time.Time `json:"disabled_at"` //null = активна, иначе время блока
	TempPasswordUntil *time.Time `json:"temp_password_until"` //null = пароль постоянный, иначе до когда живет темповый
}

//==========================================================

//список всех учеток
func listUsers(store UserStore,logger *slog.Logger) http.HandlerFunc{
	return func(w http.ResponseWriter, r *http.Request){
		ctx,cancel := context.WithTimeout(r.Context(),3*time.Second)
		defer cancel()

		list,err := store.List(ctx)
		if err != nil{
			logger.Error("получение юзеров","error",err,"request_id",RequestID(r.Context()))
			http.Error(w,"не удалось получить пользователей",http.StatusInternalServerError)
			return	
		}
		response := make([]userResponse,0,len(list))
		for _,user := range list{response = append(response,userResponse(user))}
		writeJSON(w,r,logger,http.StatusOK,response)
	}
}