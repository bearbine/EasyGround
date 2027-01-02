package httptransport

import(
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/auth"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/users"	
)

type fakeBreachChecker struct{
	breached bool
	err error
}

func(b fakeBreachChecker) IsBreached(ctx context.Context,password string)(bool,error){return b.breached,b.err}

//================================

//смена пароля
func TestChangePassword(t *testing.T){
	good := `{"current_password":"old-password-123","new_password":"new-password-123"}`
	tests := []struct{
		name string
		body string
		loginErr error
		breaches fakeBreachChecker
		storeErr error
		status int
		answer string
	}{
		//все верно: пароль сменился, тела у ответа нет
		{"success",good,nil,fakeBreachChecker{},nil,http.StatusNoContent,""},
		//утечки не ответили: меняем, человек не виноват
		{"breaches_unavailable",good,nil,fakeBreachChecker{err:errors.New("нет сети")},nil,http.StatusNoContent,""},
		//пароль есть в утечках
		{"breached",good,nil,fakeBreachChecker{breached:true},nil,http.StatusBadRequest,"этот пароль есть в утечках, выберите другой\n"},
		//403: сессия живая, неверен только пароль
		{"wrong_current",good,auth.ErrInvalidLogin,fakeBreachChecker{},nil,http.StatusForbidden,"текущий пароль неверный\n"},
		//хеширование занято другими входами
		{"busy",good,auth.ErrLoginBusy,fakeBreachChecker{},nil,http.StatusServiceUnavailable,"слишком много входов сразу, попробуйте позже\n"},
		//слишком короткий новый пароль
		{"short",`{"current_password":"old-password-123","new_password":"short"}`,nil,fakeBreachChecker{},nil,http.StatusBadRequest,auth.ErrInvalidPassword.Error()+"\n"},
		//темповый пароль нельзя оставить себе насовсем
		{"same",`{"current_password":"old-password-123","new_password":"old-password-123"}`,nil,fakeBreachChecker{},nil,http.StatusBadRequest,"новый пароль такой же, как и текущий\n"},
		//причина сбоя наружу не выходит
		{"store_error",good,nil,fakeBreachChecker{},errors.New("секрет базы"),http.StatusInternalServerError,"не удалось сменить пароль\n"},
	}
	for _,tt := range tests{
		t.Run(tt.name,func(t *testing.T){
			store := &fakeUserStore{err:tt.storeErr}
			w := sendAdmin(Deps{Users:store,Passwords: fakePasswords{},LoginChecker:fakeLoginChecker{user:users.User{ID:"user-1"},err:tt.loginErr},Breaches:tt.breaches},http.MethodPost,"/api/password",tt.body)
			if w.Code != tt.status{t.Fatalf("статус: %d, хотя %d, ответ %s",w.Code,tt.status,w.Body)}
			if got := w.Body.String(); got != tt.answer{t.Fatalf("ответ: %q, хотя %q",got,tt.answer)}
			if tt.status != http.StatusNoContent{
				if store.hash != ""{t.Fatal("отказ, а пароль в базе поменялся")}
				return
			}
			if ok,err := auth.VerifyPassword("new-password-123",store.hash); err != nil || !ok{t.Fatalf("хеш не от нового пароля: %t, %v",ok,err)}
			if store.userID != "admin-1" || !reflect.DeepEqual(store.accessHash,auth.HashToken("access-token")){t.Fatalf("юзер %q, сессия %x",store.userID,store.accessHash)}
		})
	}
}

//трготлинг пеберова пароля
func TestChangePasswordThrottle(t *testing.T){
	handler := changePassword(fakeLoginChecker{err:auth.ErrInvalidLogin},fakePasswords{},&fakeUserStore{},fakeBreachChecker{},auth.NewLoginLimiter(),slog.New(slog.DiscardHandler))
	for i := range 6{
		want := http.StatusForbidden
		if i == 5{want = http.StatusTooManyRequests}
		w := httptest.NewRecorder()

		handler.ServeHTTP(w,signed(httptest.NewRequest(http.MethodPost,"/api/password",strings.NewReader(`{"current_password":"old-password-123","new_password":"new-password-123"}`))))
		if w.Code != want{t.Fatalf("попытка %d: статус %d, хотя %d",i+1,w.Code,want)}
	}
}

//темповый пароль закрывает все
func TestChangePasswordWithTemporary(t *testing.T){
	store := &fakeUserStore{}
	until := time.Now().Add(time.Hour)
	sessions := &fakeSessionStore{user:users.User{Role:users.RoleUser,TempPasswordUntil:&until}}
	handler := NewHandler(Deps{Logger:slog.New(slog.DiscardHandler),Sessions:sessions,Users:store,Passwords: fakePasswords{},LoginChecker:fakeLoginChecker{},Breaches:fakeBreachChecker{}})

	r := httptest.NewRequest(http.MethodPost,"/api/password",strings.NewReader(`{"current_password":"old-password-123","new_password":"new-password-123"}`))
	r.Header.Set("Content-Type","application/json")
	r.Header.Set("Authorization","DPoP access-token")
	w := httptest.NewRecorder()

	handler.ServeHTTP(w,signed(r))
	if w.Code != http.StatusNoContent{t.Fatalf("статус: %d, хотя %d, ответ %s",w.Code,http.StatusNoContent,w.Body)}
}