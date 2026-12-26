package httptransport

import(
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/auth"
)

//ключ слюны в контексте
type proofKey struct{}

//токен с чужим ключом
var errForeignKey = errors.New("токен с чужим ключом")

//=================================================

//слюна запроса
//проверена requireProof
func currentProof(ctx context.Context) auth.Proof{
	proof,_ := ctx.Value(proofKey{}).(auth.Proof)
	return proof
}

//токен выдан девайсу
//слюна не юзана
func checkDevice(r *http.Request,sessions SessionStore,used *auth.UsedProofs, token string, proof auth.Proof, logger *slog.Logger) error{
	ctx,cancel := context.WithTimeout(context.WithoutCancel(r.Context()),5*time.Second)
	defer cancel()

	keyHash,username,err := sessions.FindKey(ctx,auth.HashToken(token))
	if err != nil{return err}
	if !bytes.Equal(keyHash,proof.KeyHash){
		logger.Warn("токен с чужим ключом","username",username,"addr",r.RemoteAddr,"request_id",RequestID(r.Context()))
		addr,err := clientAddr(r)
		if err == nil{err = sessions.AddTokenStolen(ctx,auth.HashToken(token),username,addr)}
		if err != nil{logger.Error("запись кражи","error",err,"request_id",RequestID(r.Context()))}

		return errForeignKey
	}
	return used.Use(proof)
}

//отказ девайсу
func deviceDenied(w http.ResponseWriter,r *http.Request,err error,logger *slog.Logger){
	switch{
		//слюна не та
		case errors.Is(err,auth.ErrInvalidProof):
			w.Header().Set("WWW-Authenticate",`DPoP error="invalid_dpop_proof"`)
			http.Error(w,"подпись запроса не принята, проверьте часы устройства",http.StatusUnauthorized)
		case errors.Is(err,auth.ErrInvalidToken),errors.Is(err,errForeignKey):
			unauthorized(w)
		default:
			logger.Error("проверка девайса","error",err,"request_id",RequestID(r.Context()))
			http.Error(w,"не удалось проверить устройство",http.StatusInternalServerError)
	}
}

//пускаю дальше ток правильную слюну
func requireProof(url string,sessions SessionStore,used *auth.UsedProofs,logger *slog.Logger,next http.Handler) http.Handler{
		return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		token,_ := headerToken(r)
		//две слюны сразу тоже отказ
		texts := r.Header.Values("DPoP")
		if len(texts) == 0 && token != ""{deviceDenied(w,r,checkDevice(r,sessions,used,token,auth.Proof{},logger),logger);return}
		if len(texts) != 1{deviceDenied(w,r,auth.ErrInvalidProof,logger);return}

		proof,err := auth.CheckProof(texts[0],auth.SignedRequest{Method:r.Method,URL:url+r.URL.EscapedPath(),Token:token},time.Now())
		if err == nil && token != ""{err = checkDevice(r,sessions,used,token,proof,logger)}
		if err != nil{deviceDenied(w,r,err,logger);return}

		next.ServeHTTP(w,r.WithContext(context.WithValue(r.Context(),proofKey{},proof)))
	})
}
