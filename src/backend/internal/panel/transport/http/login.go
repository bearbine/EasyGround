package httptransport

import(
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/netip"
	"time"
	"errors"
	"math"
	"strconv"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/auth"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/users"
)

//проверяем имя и пароль
//auth.LoginChecker () в тестах это фейк
type LoginChecker interface{Check(ctx context.Context,username string,password string)(users.User,string,error)}

//пишет трай входа в аудит
//postgres.AuditStore
type LoginJournal interface{
	AddLogin(ctx context.Context,username string, addr netip.Addr,success bool) error
	AddTokenReuse(ctx context.Context,username string,addr netip.Addr) error
}

//что присылает клиент
type loginRequest struct{
	Username string `json:"username"`
	Password string `json:"password"`
}

//респонс тру входа
type loginResponse struct{
	Username string `json:"username"`
	Role users.Role `json:"role"`
	AccessToken string `json:"access_token"`//короткий, с каждым запросом
	RefreshToken string `json:"refresh_token"`//длинный, только для обмена
	ExpiresIn int `json:"expires_in"`//сколько секунд живет короткий
	MustChangePassword bool `json:"must_change_password"`//пароль темповый, надо сменить
}

//================================================================
//адрес клиента без порта
func clientAddr(r *http.Request)(netip.Addr,error){
	addrPort,err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil{return netip.Addr{},err}

	//::ffff:192.0.2.10 перевожу в 192.0.2.10, имя сетки откидываю
	return addrPort.Addr().Unmap().WithZone(""),nil
}

//попытки кончились
func tooManyAttempts(w http.ResponseWriter,wait time.Duration){
	w.Header().Set("Retry-After",strconv.Itoa(int(math.Ceil(wait.Seconds()))))
	http.Error(w,"слишком много попыток, попробуйте позже",http.StatusTooManyRequests)
}

//вход по имени и паролю
//без записи в аудит не пропускаю вообще
func login(checker LoginChecker,passwords PasswordOpener,sessions SessionStore,journal LoginJournal,limiter *auth.LoginLimiter,logger *slog.Logger) http.HandlerFunc{
	return func(w http.ResponseWriter, r *http.Request){
		var request loginRequest
		if !readJSON(w,r,&request){return}

		fail := func(step string,err error){
			logger.Error(step,"error",err,"request_id",RequestID(r.Context()))
			http.Error(w,"не удалось войти",http.StatusInternalServerError)
		}
			addr,err := clientAddr(r)
			if err != nil{fail("адрес клиента",err);return}
			if wait := limiter.Try(addr.String()); wait>0{
				logger.Warn("вход отложен","addr",addr,"wait",wait,"request_id",RequestID(r.Context()))
				tooManyAttempts(w,wait)
				return
			}

			ctx,cancel := context.WithTimeout(r.Context(),10*time.Second)
			defer cancel()

			password,err := passwords.OpenPassword(ctx,currentProof(r.Context()).KeyHash,request.Password)
			if errors.Is(err,auth.ErrSealed){http.Error(w,err.Error(),http.StatusBadRequest); return}
			if err != nil{limiter.Success(addr.String()); fail("пароль не открыт",err);return}

			user,passwordHash,err := checker.Check(ctx,request.Username,password)
			if errors.Is(err,auth.ErrLoginBusy){
				limiter.Success(addr.String())
				http.Error(w,"слишком много входов сразу, попробуйте позже",http.StatusServiceUnavailable)
				return
			}
			success := err == nil
			if !success && !errors.Is(err,auth.ErrInvalidLogin){fail("проверка входа",err); return}
			
			auditCtx,cancelAudit := context.WithTimeout(context.WithoutCancel(r.Context()),3*time.Second)
			defer cancelAudit()
			if err := journal.AddLogin(auditCtx,request.Username,addr,success); err != nil{limiter.Success(addr.String());fail("запись в аудит",err);return}
			if !success{http.Error(w,auth.ErrInvalidLogin.Error(),http.StatusUnauthorized);return}
			limiter.Success(addr.String())

			accessToken,accessHash := auth.NewToken()
			refreshToken,refreshHash := auth.NewToken()
			err = sessions.Create(ctx,user.ID,passwordHash,currentProof(r.Context()).KeyHash,accessHash,refreshHash)
			if errors.Is(err,auth.ErrInvalidLogin){http.Error(w,auth.ErrInvalidLogin.Error(),http.StatusUnauthorized);return}
			if err != nil{fail("создание сессии",err);return}
			//#nosec G117 
			//НЕ СТИРАТЬ ИНАЧЕ УПАДЕТ CI
			body,err := json.Marshal(loginResponse{
				Username:user.Username,
				Role:user.Role,
				AccessToken:accessToken,
				RefreshToken:refreshToken,
				ExpiresIn:int(auth.AccessTTL.Seconds()),
				MustChangePassword:user.TempPasswordUntil != nil,
			})
			if err != nil{fail("подготовка ответа",err);return}
			w.Header().Set("Content-Type","application/json")
			w.Header().Set("Cache-Control","no-store") 
			if _,err := w.Write(body); err != nil{logger.Error("отправка ответа","error",err,"request_id",RequestID(r.Context()))}
		
	}
}