package httptransport

import(
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/auth"
)

//есть ли пароль в утечках
//auth.BreachChecker
type BreachChecker interface{IsBreached(ctx context.Context,password string)(bool,error)}

//реквест на смену пароля
type ChangePasswordRequest struct{
	CurrentPassword string `json:"current_password"` //какой сейчас
	NewPassword string `json:"new_password"`//какой хочет
}

//====================================================================

//смена своего пароля, остальные сессии закроются
func changePassword(checker LoginChecker,passwords PasswordOpener,store UserStore,breaches BreachChecker,limiter *auth.LoginLimiter,logger *slog.Logger) http.HandlerFunc{
	return func(w http.ResponseWriter, r *http.Request){
		var request ChangePasswordRequest
		if !readJSON(w,r,&request){return}

		fail := func(step string,err error){
			logger.Error(step,"error",err,"request_id",RequestID(r.Context()))
			http.Error(w,"не удалось сменить пароль",http.StatusInternalServerError)
		}

		device := currentProof(r.Context()).KeyHash
		var errCurrent,errFresh error
		request.CurrentPassword,errCurrent = passwords.OpenPassword(r.Context(),device,request.CurrentPassword)
		request.NewPassword,errFresh = passwords.OpenPassword(r.Context(),device,request.NewPassword)
		err := errors.Join(errCurrent,errFresh)
		if errors.Is(err,auth.ErrSealed){http.Error(w,auth.ErrSealed.Error(),http.StatusBadRequest);return}
		if err != nil{fail("пароли не открыты",err);return}
		if err := auth.ValidatePassword(request.NewPassword); err != nil{http.Error(w,err.Error(),http.StatusBadRequest); return}
		if request.NewPassword == request.CurrentPassword{http.Error(w,"новый пароль такой же, как и текущий",http.StatusBadRequest);return}

		addr,err := clientAddr(r)
		if err != nil{fail("адрес клиента",err);return}
		if wait := limiter.Try(addr.String()); wait > 0{tooManyAttempts(w,wait);return}

		ctx,cancel := context.WithTimeout(r.Context(),12*time.Second)
		defer cancel()
		_,oldHash,err := checker.Check(ctx,currentUser(r.Context()).Username,request.CurrentPassword)
		if errors.Is(err,auth.ErrLoginBusy){
			limiter.Success(addr.String())
			http.Error(w,"слишком много входов сразу, попробуйте позже",http.StatusServiceUnavailable)
			return
		}
		//403, не 401. сессия жива ес что
		if errors.Is(err,auth.ErrInvalidLogin){http.Error(w,"текущий пароль неверный",http.StatusForbidden);return}
		if err != nil{fail("проверка текущего пароля",err); return}
		limiter.Success(addr.String())

		breached,err := breaches.IsBreached(ctx,request.NewPassword)
		if err != nil{logger.Warn("проверка утечек недоступна","error",err,"request_id",RequestID(r.Context()))}
		if breached{http.Error(w,"этот пароль есть в утечках, выберите другой",http.StatusBadRequest);return}

		hash,err := auth.HashPassword(request.NewPassword)
		if err != nil{fail("хеш нового пароля",err);return}
		token,_ := headerToken(r)//requireLogin ПРОВЕРИЛ УЖЕ
		err = store.ChangePassword(ctx,currentActor(r),oldHash,hash,auth.HashToken(token))
		if errors.Is(err,auth.ErrInvalidLogin){http.Error(w,"текущий пароль неверный",http.StatusForbidden);return}
		if err != nil{fail("смена пароля",err);return}

		w.WriteHeader(http.StatusNoContent)
		
	}
}