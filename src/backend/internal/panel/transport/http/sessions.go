package httptransport

import(
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"
	"errors"
	"net/netip"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/auth"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/users"
)

//хранит сессии
//postgres.SessionStore
type SessionStore interface{
	Create(ctx context.Context, userID,passwordHash string,keyHash,accessHash,refreshHash []byte) error
	Refresh(ctx context.Context, oldHash,accessHash,refreshHash []byte)(users.User,error)
	Close(ctx context.Context,accessHash []byte) error
	FindUser(ctx context.Context,accessHash []byte)(users.User,error)
	FindKey(ctx context.Context,tokenHash []byte)([]byte,string,error)
	AddTokenStolen(ctx context.Context,tokenHash []byte,username string,addr netip.Addr) error
}

//что присылает клиент на обмен
type refreshRequest struct{
	RefreshToken string `json:"refresh_token"`
}

type refreshResponse struct{
	AccessToken string `json:"access_token"`//короткий для каждого запроса
	RefreshToken string `json:"refresh_token"`//длинный ток для обюмена
	ExpiresIn int `json:"expires_in"`//скок сек живет короткий
}

//==========================================================

//обмен длинного на новую пару
func refresh(sessions SessionStore,used *auth.UsedProofs,journal LoginJournal,logger *slog.Logger) http.HandlerFunc{
	return func(w http.ResponseWriter, r *http.Request){
		var request refreshRequest
		if !readJSON(w,r,&request){return}

		fail := func(step string, err error){
			logger.Error(step,"error",err,"request_id",RequestID(r.Context()))
			http.Error(w,"не удалось обновить сессию",http.StatusInternalServerError)
		}
		addr,err := clientAddr(r)
		if err != nil{fail("адрес клиента",err); return}
		if err := checkDevice(r,sessions,used,request.RefreshToken,currentProof(r.Context()),logger); err != nil{deviceDenied(w,r,err,logger);return}

		ctx,cancel := context.WithTimeout(r.Context(),5*time.Second)
		defer cancel()

		accessToken,accessHash := auth.NewToken()
		refreshToken,refreshHash := auth.NewToken()
		user,err := sessions.Refresh(ctx,auth.HashToken(request.RefreshToken),accessHash,refreshHash)
		reused := errors.Is(err,auth.ErrTokenReused)
		if reused{
			auditCtx,cancelAudit := context.WithTimeout(context.WithoutCancel(r.Context()),3*time.Second)
			defer cancelAudit()
			if err := journal.AddTokenReuse(auditCtx,user.Username,addr); err != nil{
			logger.Error("запись повтора в аудит","error",err,"username",user.Username,"addr",addr,"request_id",RequestID(r.Context()))
			}
		}
		if reused || errors.Is(err,auth.ErrInvalidToken){unauthorized(w);return}
		if err != nil{fail("обмен токена",err);return}
		//#nosec G117
		//НЕ УДАЛЯТЬ ИНАЧЕ УРОНИТЕ CI
		body,err := json.Marshal(refreshResponse{
			AccessToken: accessToken,
			RefreshToken: refreshToken,
			ExpiresIn: int(auth.AccessTTL.Seconds()),
		})
		if err != nil{fail("подготовка ответа",err); return}
		w.Header().Set("Content-Type","application/json")
		w.Header().Set("Cache-Control","no-store")
		if _,err := w.Write(body); err != nil{logger.Error("отправка ответа","error",err,"request_id",RequestID(r.Context()))}
	}
}

//закрываем сессию по короткому
//при просроченном или повторном даст 204
func logout(sessions SessionStore,logger *slog.Logger) http.HandlerFunc{
	return func(w http.ResponseWriter,r *http.Request){
		token,ok := headerToken(r)
		if !ok{unauthorized(w); return}

		ctx,cancel := context.WithTimeout(context.WithoutCancel(r.Context()),5*time.Second)
		defer cancel()

		if err := sessions.Close(ctx,auth.HashToken(token)); err != nil{
			logger.Error("выход","error",err,"request_id",RequestID(r.Context()))
			http.Error(w,"не удалось выйти",http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}