package httptransport

import(
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/auth"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/users"
)

//хранит сессии
//postgres.SessionStore
type SessionStore interface{
	Create(ctx context.Context,userID string, accessHash,refreshHash []byte) error
	Refresh(ctx context.Context, oldHash,accessHash,refreshHash []byte)(users.User,error)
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
func refresh(sessions SessionStore,logger *slog.Logger) http.HandlerFunc{
	return func(w http.ResponseWriter, r *http.Request){
		var request refreshRequest
		if !readJSON(w,r,&request){return}

		fail := func(step string, err error){
			logger.Error(step,"error",err,"request_id",RequestID(r.Context()))
			http.Error(w,"не удалось обновить сессию",http.StatusInternalServerError)
		}

		ctx,cancel := context.WithTimeout(r.Context(),5*time.Second)
		defer cancel()

		accessToken,accessHash := auth.NewToken()
		refreshToken,refreshHash := auth.NewToken()
		_,err := sessions.Refresh(ctx,auth.HashToken(request.RefreshToken),accessHash,refreshHash)
		if err != nil{fail("обмен токена",err); return}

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