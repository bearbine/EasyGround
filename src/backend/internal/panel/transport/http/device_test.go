package httptransport

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"io"
	"net/http"
	"net/netip"
	"time"
	"errors"
	"bytes"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/auth"
)

//с которого идут запросы
var testDevice,_ = ecdsa.GenerateKey(elliptic.P256(),rand.Reader)

//подпись запроса девайсом
func signed(r *http.Request) *http.Request{
	token,_ := headerToken(r)
	body,errBody := io.ReadAll(r.Body)
	r.Body = io.NopCloser(bytes.NewReader(body))
	text,err := auth.SignProof(testDevice,auth.SignedRequest{Method:r.Method,URL:r.URL.EscapedPath(),Token:token,Body:body},time.Now())
	if err := errors.Join(errBody,err); err != nil{panic(err)}
	r.Header.Set("DPoP",text)

	//обработчик могут звать даж без requireProof
	return r.WithContext(context.WithValue(r.Context(),proofKey{},auth.Proof{BodyHash:auth.HashBody(body)}))
}

//кражу проверяет TestPanel
func (s *fakeSessionStore) AddTokenStolen(ctx context.Context,tokenHash []byte,username string, addr netip.Addr) error{return nil}

//================================================

//все сессии в тестах выданы этому девайсу
func (s *fakeSessionStore) FindKey(ctx context.Context,tokenHash []byte)([]byte,string,error){
	text,err := auth.SignProof(testDevice,auth.SignedRequest{},time.Now())
	if err != nil{return nil,"",err}
	proof,err := auth.CheckProof(text,auth.SignedRequest{},time.Now())

	return proof.KeyHash,s.user.Username,err
}