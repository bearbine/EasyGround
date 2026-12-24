package httptransport

import(
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/auth"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/users"
)

//какой заголовок принимаем, а какой нет
func TestBearerToken(t *testing.T){
	tests := []struct{
		name string
		header string
		token string
		ok bool
	}{
		//обычный запрос
		{"valid","Bearer abc","abc",true},
		//по стандарту регистр слова Bearer не важен
		{"lowercase","bearer abc","abc",true},
		//заголовка нет
		{"missing","","",false},
		//слово есть, токена нет
		{"no_token","Bearer","",false},
		{"empty_token","Bearer ","",false},
		//токен без слова Bearer
		{"no_scheme","abc","",false},
		//другой способ входа
		{"basic","Basic abc","",false},
	}
	for _,tt := range tests{
		t.Run(tt.name,func(t*testing.T){
			r := httptest.NewRequest(http.MethodGet,"/",nil)
			r.Header.Set("Authorization",tt.header)
			token,ok := bearerToken(r)
			if token != tt.token || ok != tt.ok{t.Fatalf("получили %q %t, хотя %q, %t",token,ok,tt.token,tt.ok)}
		})
	}
}

//кого пускаем а кого не
func TestRequireLogin(t *testing.T){
	tokenHash := [][]byte{auth.HashToken("access-token")}
	tests := []struct{
		name string
		header string
		err error
		status int
		body string
		challenge string
		found [][]byte
	}{
		//токен действует: запрос дошел до обработчика
		{"success","Bearer access-token",nil,http.StatusOK,"admin","",tokenHash},
		//без токена базу даже не спрашиваем
		{"no_token","",nil,http.StatusUnauthorized,"войдите заново\n","Bearer",nil},
		//токен неизвестен, просрочен или сессия закрыта
		{"invalid","Bearer access-token",auth.ErrInvalidToken,http.StatusUnauthorized,"войдите заново\n","Bearer",tokenHash},
		//сбой базы: не пускаем, причина наружу не выходит
		{"store_error","Bearer access-token",errors.New("секрет базы"),http.StatusInternalServerError,"не удалось проверить вход\n","",tokenHash},
	}
	for _,tt := range tests{
		t.Run(tt.name,func(t *testing.T){
			sessions := &fakeSessionStore{user:users.User{Username:"admin"},err:tt.err}
			inside := http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){_,_ = w.Write([]byte(currentUser(r.Context()).Username))})
			handler := requireLogin(sessions,slog.New(slog.DiscardHandler),inside)
			r := httptest.NewRequest(http.MethodGet, "/",nil)
			r.Header.Set("Authorization",tt.header)
			w := httptest.NewRecorder()
			handler.ServeHTTP(w,r)

			if w.Code != tt.status{t.Fatalf("статус: %d, хотя %d",w.Code,tt.status)}
			if got := w.Body.String(); got != tt.body{t.Fatalf("ответ: %q, хотя %q",got,tt.body)}
			if got := w.Header().Get("WWW-Authenticate"); got != tt.challenge{t.Fatalf("WWW-Authenticate: %q, хотя %q",got,tt.challenge)}
			if !reflect.DeepEqual(sessions.found,tt.found){t.Fatalf("искали: %x, хотя %x",sessions.found,tt.found)}
		})
	}
}