package httptransport

import(
	"context"
	"log/slog"
	"net/http"
	"time"
	"crypto/rand"
	"errors"	

	"github.com/bearbine/EasyGround/src/backend/internal/panel/users"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/auth"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/audit"	
)

//учетки панели
//postgres.UserStore
type UserStore interface{
	List(ctx context.Context)([]users.User,error)
	CreateTemporary(ctx context.Context,actor audit.Actor,username string,passwordHash string, role users.Role)(users.User,error)
	ChangePassword(ctx context.Context, actor audit.Actor, oldHash,passwordHash string, accessHash []byte) error
	SetDisabled(ctx context.Context, actor audit.Actor, userID string, disabled bool) error
	ResetPassword(ctx context.Context,actor audit.Actor, userID string, passwordHash string) error
}

//реквест на создание от админа
type createUserRequest struct{
	Username string `json:"username"`
	Role users.Role `json:"role"`
	Key []byte `json:"key"`
}

//новая учетка и ее пароль
type createUserResponse struct{
	User userResponse `json:"user"`
	Password string `json:"password"`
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

//темп пароль ток один раз
type resetPasswordResponse struct{
	Password string `json:"password"`
}

//реквест на сброс
type resetPasswordRequest struct{
	Key []byte `json:"key"`//чем запереть темповый пароль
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

//создает учетку
func createUser(store UserStore,logger *slog.Logger) http.HandlerFunc{
	return func(w http.ResponseWriter,r *http.Request){
		var request createUserRequest
		if !readJSON(w,r,&request){return}
		
		fail := func(step string,err error){
			logger.Error(step,"error",err,"request_id",RequestID(r.Context()))
			http.Error(w,"не удалось создать пользователя",http.StatusInternalServerError)
		}
		password := rand.Text()//26 символов, подобрать нереально
		sealed,err := auth.SealPassword(request.Key,currentProof(r.Context()).KeyHash,password)
		if err != nil{http.Error(w,"нужен ключ для временного пароля",http.StatusBadRequest);return}
		hash,err := auth.HashPassword(password)
		if err != nil{fail("хеш временного пароля",err);return}

		ctx,cancel := context.WithTimeout(r.Context(),3*time.Second)
		defer cancel()

		user,err := store.CreateTemporary(ctx,currentActor(r),request.Username,hash,request.Role)
		switch{
		case errors.Is(err,users.ErrInvalidUsername),errors.Is(err,users.ErrInvalidRole):
			http.Error(w,err.Error(),http.StatusBadRequest)
			return
		case errors.Is(err,users.ErrUsernameTaken):
			http.Error(w,err.Error(),http.StatusConflict)
			return
		case err != nil:
			fail("создание юзера",err)
			return
		}
		w.Header().Set("Cache-Control","no-store")
		writeJSON(w,r,logger,http.StatusCreated,createUserResponse{userResponse(user),sealed})
	}
}

//отключает или включает учетку
func setUserDisabled(store UserStore,logger *slog.Logger,disabled bool) http.HandlerFunc{
	return func(w http.ResponseWriter, r *http.Request){
		ctx,cancel := context.WithTimeout(r.Context(),3*time.Second)
		defer cancel()

		err := store.SetDisabled(ctx,currentActor(r),r.PathValue("id"),disabled)
		switch{
		case errors.Is(err,users.ErrActorDisabled):
			unauthorized(w)
		case errors.Is(err,users.ErrNotFound):
			http.Error(w,err.Error(),http.StatusNotFound)
		case errors.Is(err,users.ErrSelfDisable):
			http.Error(w,err.Error(),http.StatusConflict)
		case err != nil:
			logger.Error("отключение юзера","error",err,"request_id",RequestID(r.Context()))
			http.Error(w,"не удалось изменить пользователя",http.StatusInternalServerError)
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}
}

//выдача темп пароля вместо забытого
func resetPassword(store UserStore,logger *slog.Logger) http.HandlerFunc{
	return func(w http.ResponseWriter, r *http.Request){
		var request resetPasswordRequest
		if !readJSON(w,r,&request){return}

		fail := func(step string,err error){
			logger.Error(step,"error",err,"request_id",RequestID(r.Context()))
			http.Error(w,"не удалось сбросить пароль",http.StatusInternalServerError)
		}
		
		password := rand.Text()//как при создании
		sealed,err := auth.SealPassword(request.Key,currentProof(r.Context()).KeyHash,password)
		if err != nil{http.Error(w,"нужен ключ для временного пароля",http.StatusBadRequest);return}
		hash,err := auth.HashPassword(password)
		if err != nil{fail("хеш временного пароля",err);return}

		ctx,cancel := context.WithTimeout(r.Context(),3*time.Second)
		defer cancel()

		err = store.ResetPassword(ctx,currentActor(r),r.PathValue("id"),hash)
		switch{
			case errors.Is(err,users.ErrNotFound):
				http.Error(w,err.Error(),http.StatusNotFound)
			return
			case errors.Is(err,users.ErrSelfReset):
				http.Error(w,err.Error(),http.StatusConflict)
			return
			case err != nil:
				fail("сброс пароля",err)
			return
		}
		w.Header().Set("Cache-Control","no-store")
		writeJSON(w,r,logger,http.StatusOK,resetPasswordResponse{sealed})
	}
}