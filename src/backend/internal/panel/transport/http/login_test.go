package httptransport

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"encoding/json"
	"fmt"
	"time"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/auth"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/users"
)

//вместо трушной проверки пароля ответ будет тем что дал тест
type fakeLoginChecker struct{
	user users.User
	err error
}
//ретурнит заготовленный ответ без чека пароля
func(c fakeLoginChecker) Check(ctx context.Context,username string, password string)(users.User,string,error){return c.user,"",c.err}
//один рекорд для отправлив в аудит
type loginRecord struct{
	username string
	addr string
	success bool
}
//вместо аудита, складываем в память
type fakeLoginJournal struct{
	records []loginRecord
	reuses []reuseRecord
	err error
}

type reuseRecord struct{
	username string
	addr string
}

//вместо кипера
type fakePasswords struct{err error}
func(p fakePasswords) PasswordKey(ctx context.Context)([]byte,error){return nil,p.err}
func(p fakePasswords) OpenPassword(ctx context.Context,device []byte,sealed string)(string,error){return sealed,p.err}

//====================================================

//ретурним запись в аудите для свера
func(j *fakeLoginJournal) AddLogin(ctx context.Context,username string,addr netip.Addr, success bool) error{
	if err := ctx.Err(); err != nil{return err}//с отменой запроса база ниче не будет записывать
	j.records = append(j.records,loginRecord{username,addr.String(),success})
	
	return j.err
}
//отправляем запрос на вход единого ип
func sendLogin(handler http.Handler) *httptest.ResponseRecorder{
	r := httptest.NewRequest(http.MethodPost,"/api/login",strings.NewReader(`{"username":"Admin","password":"passpasspass"}`))
	r.RemoteAddr = "192.0.2.10:50000"
	w := httptest.NewRecorder()
	handler.ServeHTTP(w,signed(r))

	return w
}
//повторы уходят в память
func(j *fakeLoginJournal) AddTokenReuse(ctx context.Context,username string,addr netip.Addr) error{
	if err := ctx.Err(); err != nil{return err}
	j.reuses = append(j.reuses,reuseRecord{username,addr.String()})
	
	return j.err
}
//=============================
//тру вход: 200, имя/роль/токены в боди,хеши в дб + аудит
func TestLoginSuccess(t *testing.T){
	checker := fakeLoginChecker{user:users.User{ID:"user-1",Username:"admin",Role:users.RoleAdmin}}
	journal := &fakeLoginJournal{}
	sessions := &fakeSessionStore{}
	handler := login(checker,fakePasswords{},sessions,journal,auth.NewLoginLimiter(),slog.New(slog.DiscardHandler))

	w := sendLogin(handler)
	if w.Code != http.StatusOK{t.Fatalf("статус: %d, хотя %d",w.Code,http.StatusOK)}

	//токены каждый раз новые
	//постоянно достаем
	var got loginResponse
	if err := json.Unmarshal(w.Body.Bytes(),&got); err != nil{t.Fatalf("разбор ответа: %v",err)}
	
	//поровнание ответа что ыб не было проскока
	want := fmt.Sprintf(`{"username":"admin","role":"admin","access_token":%q,"refresh_token":%q,"expires_in":300,"must_change_password":false}`,got.AccessToken,got.RefreshToken)
	if body := w.Body.String(); body != want{t.Fatalf("ответ: %s, хотя %s",body,want)}
	//токены не должны осесть в кеше
	if cache := w.Header().Get("Cache-Control"); cache != "no-store"{t.Fatalf("Cache-Control: %q, хотя no-store",cache)}

	//в дб ушли хеши ИМЕННО этих
	session := []sessionRecord{{"user-1",auth.HashToken(got.AccessToken),auth.HashToken(got.RefreshToken)}}
	if !reflect.DeepEqual(sessions.created,session){t.Fatalf("сессии: %+v, хотя %+v",sessions.created,session)}
	if len(journal.records) != 1{t.Fatalf("записей в аудите: %d, хотя 1",len(journal.records))}

	record := loginRecord{"Admin","192.0.2.10",true}
	if journal.records[0] != record{t.Fatalf("аудит: %+v, хотя %+v",journal.records[0],record)}
}

//отказ какой статус и текст видит клиент и что попадет в аудит
func TestLoginFailure(t *testing.T){
	tests := []struct{
		name string
		checkErr error
		journalErr error
		status int
		body string
		records []loginRecord
	}{
		//имя или пароль не подошли: отказ остается в аудите
		{"invalid",auth.ErrInvalidLogin,nil,http.StatusUnauthorized,"неверное имя или пароль\n",[]loginRecord{{"Admin","192.0.2.10",false}}},
		//до проверки пароля не дошло: в аудит писать нечего
		{"busy",auth.ErrLoginBusy,nil,http.StatusServiceUnavailable,"слишком много входов сразу, попробуйте позже\n",nil},
		//сбой базы: причина наружу не выходит
		{"store_error",errors.New("секрет базы"),nil,http.StatusInternalServerError,"не удалось войти\n",nil},
		//пароль верный, но аудит не записался: не пускаем
		{"journal_error",nil,errors.New("секрет аудита"),http.StatusInternalServerError,"не удалось войти\n",[]loginRecord{{"Admin","192.0.2.10",true}}},
	}

	for _,tt := range tests{
		t.Run(tt.name,func(t *testing.T){
			checker := fakeLoginChecker{err:tt.checkErr}
			journal := &fakeLoginJournal{err:tt.journalErr}
			sessions := &fakeSessionStore{}
			w := sendLogin(login(checker,fakePasswords{},sessions,journal,auth.NewLoginLimiter(),slog.New(slog.DiscardHandler)))
			if w.Code != tt.status{t.Fatalf("статус: %d, хотя %d",w.Code,tt.status)}
			if got := w.Body.String(); got != tt.body{t.Fatalf("ответ: %q, хотя %q",got,tt.body)}
			if !slices.Equal(journal.records,tt.records){t.Fatalf("аудит: %+v, хотя %+v",journal.records,tt.records)}
			if len(sessions.created) != 0{t.Fatalf("сессий: %d, хотя 0",len(sessions.created))}
		})
	}
}

//пароль верный, но база не записала сессию
//тогда токен не даем
func TestLoginSessionError(t *testing.T){
	sessions := &fakeSessionStore{err:errors.New("секрет базы")}
	w := sendLogin(login(fakeLoginChecker{},fakePasswords{},sessions,&fakeLoginJournal{},auth.NewLoginLimiter(),slog.New(slog.DiscardHandler)))
	if w.Code != http.StatusInternalServerError{t.Fatalf("статус %d, хотя %d",w.Code,http.StatusInternalServerError)}
	if got := w.Body.String(); got != "не удалось войти\n"{t.Fatalf("ответ: %q, хотя \"не удалось войти\"",got)}
}

//отказная попытка в вводе пароля с одного ип
func TestLoginThrottle(t *testing.T){
	synctest.Test(t,func(t *testing.T){
		journal := &fakeLoginJournal{}
		handler := login(fakeLoginChecker{err:auth.ErrInvalidLogin},fakePasswords{},&fakeSessionStore{},journal,auth.NewLoginLimiter(),slog.New(slog.DiscardHandler))

		for i:=range 5{
			if w:= sendLogin(handler); w.Code != http.StatusUnauthorized{t.Fatalf("попытка %d: %d, хотя %d",i+1,w.Code,http.StatusUnauthorized)}
		}
		w := sendLogin(handler)
		if w.Code != http.StatusTooManyRequests{t.Fatalf("статус: %d,хотя %d",w.Code,http.StatusTooManyRequests)}
		if got := w.Header().Get("Retry-After"); got != "60"{t.Fatalf("Retry-After: %q, хотя 60",got)}
		if len(journal.records) != 5{t.Fatalf("записей в аудите: %d, хотя 5",len(journal.records))}
	})
}

//удачный вход и занятая очередь не потратят попытку
func TestLoginReturnsAttempt(t *testing.T){
	tests := []struct{
		name string
		passwordErr error
		err error
		journalErr error
		status int
	}{
		//вошел с верным паролем
		{"success",nil,nil,nil,http.StatusOK},
		//пароль не проверил клиент не виноват
		{"busy",nil,auth.ErrLoginBusy,nil,http.StatusServiceUnavailable},
		//кипер лежит, вход записать некому
		{"keeper_off",nil,nil,errors.New("кипер лежит"),http.StatusInternalServerError},
		//кипер лежит, пароль открыть некому
		{"keeper_off_password",errors.New("кипер лежит"),nil,nil,http.StatusInternalServerError},
	}
	for _,tt := range tests{
		t.Run(tt.name,func(t *testing.T){
			handler := login(fakeLoginChecker{err:tt.err},fakePasswords{err:tt.passwordErr},&fakeSessionStore{},&fakeLoginJournal{err:tt.journalErr},auth.NewLoginLimiter(),slog.New(slog.DiscardHandler))
			for i := range 10{if w:= sendLogin(handler); w.Code != tt.status{t.Fatalf("попытка %d: %d, хотя %d",i+1,w.Code,tt.status)}}
		})
	}
}

//если клиент отключен во время вейта ответа то добавляем его в аудит
func TestLoginClientGone(t *testing.T){
	journal := &fakeLoginJournal{}
	handler := login(fakeLoginChecker{err:auth.ErrInvalidLogin},fakePasswords{},&fakeSessionStore{},journal,auth.NewLoginLimiter(),slog.New(slog.DiscardHandler))
	ctx,cancel := context.WithCancel((t.Context()))
	cancel()
	r := httptest.NewRequestWithContext(ctx,http.MethodPost,"/api/login",strings.NewReader(`{"username":"Admin","password":"passpasspass"}`))
	
	handler.ServeHTTP(httptest.NewRecorder(),signed(r))
	if len(journal.records) != 1{t.Fatalf("записей в аудите: %d, хотя 1",len(journal.records))}
}

//один комп = один ип
func TestClientAddr(t *testing.T){
	tests := []struct{
		name string
		remote string
		want string
	}{
		//порт меняется при каждом подключении, его отбрасываем
		{"ipv4","192.0.2.10:50000","192.0.2.10"},
		//тот же ipv4, записанный как ipv6
		{"ipv4_in_ipv6","[::ffff:192.0.2.10]:50000","192.0.2.10"},
		//после % идет имя сетевой карты сервера, к клиенту оно не относится
		{"ipv6_zone","[fe80::1%eth0]:50000","fe80::1"},
	}
	for _,tt := range tests{
		t.Run(tt.name,func(t *testing.T){
			got,err := clientAddr(&http.Request{RemoteAddr:tt.remote})
			if err != nil{t.Fatalf("ошибка: %v",err)}
			if got.String() != tt.want{t.Fatalf("адрес: %s, хотя %s",got,tt.want)}
		})
	}
}

//вход доступен по своему ип и принимает только дЖСОНЫ
func TestLoginRoute(t *testing.T){
	tests := []struct{
		name string
		contentType string
		status int
	}{
		//обычный запрос доходит до обработчика входа
		{"json","application/json",http.StatusOK},
		//форма с чужого сайта может прислать только такой тип, ее не пускаем
		{"form","text/plain",http.StatusUnsupportedMediaType},
	}
	for _,tt := range tests{
		t.Run(tt.name,func(t *testing.T){
			handler := NewHandler(Deps{
				Logger:slog.New(slog.DiscardHandler),
				Hosts:emptyHostStore{},
				LoginChecker:fakeLoginChecker{},
				Passwords:fakePasswords{},
				LoginJournal:&fakeLoginJournal{},
				Sessions:&fakeSessionStore{},
			})
			r := httptest.NewRequest(http.MethodPost,"/api/login",strings.NewReader(`{"username":"Admin","password":"passpasspass"}`))
			r.Header.Set("Content-Type",tt.contentType)
			w := httptest.NewRecorder()
			handler.ServeHTTP(w,signed(r))
			if w.Code != tt.status{t.Fatalf("статус: %d,хотя %d",w.Code,tt.status)}
		})
	}
}

//вход с темп паролем
//клиенту надо менять его
func TestLoginTemporaryPassword(t *testing.T){
	until := time.Now().Add(time.Hour)
	checker := fakeLoginChecker{user:users.User{Username:"max",TempPasswordUntil:&until}}
	w := sendLogin(login(checker,fakePasswords{},&fakeSessionStore{},&fakeLoginJournal{},auth.NewLoginLimiter(),slog.New(slog.DiscardHandler)))
	if w.Code != http.StatusOK{t.Fatalf("статус: %d, хотя %d",w.Code,http.StatusOK)}

	var got loginResponse
	if err := json.Unmarshal(w.Body.Bytes(),&got); err != nil{t.Fatalf("разбор ответа: %v",err)}
	if !got.MustChangePassword{t.Fatal("must_change_password: false, хотя пароль темповый")}
}
