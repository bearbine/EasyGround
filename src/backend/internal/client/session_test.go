package client

import(
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"bytes"
	"encoding/json"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/auth"
)

//=====================================

//короткий кончился
func TestClientRenew(t *testing.T){
	answers := map[string]string{
		"/api/login":`{"access_token":"short-1","refresh_token":"long-1","expires_in":300}`,
		"/api/refresh":`{"access_token":"short-2","refresh_token":"long-2","expires_in":300}`,
	}
	key,err := auth.PasswordKey(bytes.Repeat([]byte{7},32))
	if err != nil{t.Fatalf("ключ: %v",err)}
	calls := make(chan string,10)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		token := strings.TrimPrefix(r.Header.Get("Authorization"),"DPoP ")
		request := auth.SignedRequest{Method:r.Method,URL:"http://"+r.Host+r.URL.Path,Token:token}
		body,_ := io.ReadAll(r.Body)
		proof,err := auth.CheckProof(r.Header.Get("DPoP"), request,time.Now())
		if err != nil || proof.BodyHash != auth.HashBody(body){t.Errorf("%s: %v, хеш %q",r.URL.Path,err,proof.BodyHash)}
		if r.URL.Path == "/api/login"{
			var sent map[string]string
			if err := json.Unmarshal(body,&sent); err != nil{t.Errorf("вход: %v",err)}
			password,err := auth.OpenPassword(key,proof.KeyHash,sent["password"])
			if err != nil || strings.Contains(string(body),"secret"){t.Errorf("пароль не заперт: %s %v",body,err)}
			body = []byte(sent["username"]+" "+password)
		}

		calls <- r.URL.Path+" "+token+" "+string(body)
		_,_ = io.WriteString(w,answers[r.URL.Path])
	}))
	defer server.Close()
	panel,err := New(server.Listener.Addr().String())

	if err != nil{t.Fatalf("клиент: %v",err)}
	panel.TrustKey(key.PublicKey().Bytes())
	if _,err := panel.Login(t.Context(),"vova","secret"); err != nil{t.Fatalf("вход: %v",err)}
	if err := panel.Do(t.Context(),http.MethodGet,"/api/hosts",nil,nil); err != nil{t.Fatalf("хосты: %v",err)}
	panel.renewAt = time.Now()
	if err := panel.Do(t.Context(),http.MethodGet,"/api/audit?limit=5",nil,nil); err != nil{t.Fatalf("аудит: %v",err)}
	close(calls)

	for _,want := range []string{
		`/api/login  vova secret`,
		`/api/hosts short-1 `,
		`/api/refresh  {"refresh_token":"long-1"}`,
		`/api/audit short-2 `,
	}{
		if got := <-calls; got != want{t.Fatalf("запрос %q, хотя %q",got,want)}
	}
}