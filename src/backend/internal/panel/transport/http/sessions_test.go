package httptransport

import(
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"errors"
	"slices"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/auth"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/users"
)

//что попросили сохранить
type sessionRecord struct{
	userID string
	accessHash []byte
	refreshHash []byte
}
//вместо базы
type fakeSessionStore struct{
	created []sessionRecord
	err error
	oldHash []byte
	user users.User
	closed [][]byte
	found [][]byte
}

//=====================================================

//запомнит сессию или ретурним ошибку
func(s *fakeSessionStore) Create(ctx context.Context, userID,passwordHash string, keyHash,accessHash,refreshHash []byte) error{
	if s.err != nil{return s.err}
	s.created = append(s.created,sessionRecord{userID,accessHash,refreshHash})
	
	return nil
}

//запомнит обмен
func(s *fakeSessionStore) Refresh(ctx context.Context,oldHash,accessHash,refreshHash []byte)(users.User,error){
	s.oldHash = oldHash
	if s.err != nil{return s.user,s.err}
	s.created = append(s.created,sessionRecord{s.user.ID,accessHash,refreshHash})
	
	return s.user,nil
}

//запомнит закрытие
func (s *fakeSessionStore) Close(ctx context.Context, accessHash []byte) error{
	if err := ctx.Err(); err != nil{return err}
	if s.err != nil{return s.err}
	s.closed = append(s.closed,accessHash)

	return nil
}
//ретурним юзера по короткому
func(s *fakeSessionStore) FindUser(ctx context.Context, accessHash []byte)(users.User,error){
	s.found = append(s.found,accessHash)
	return s.user,s.err
}

//=================================

//сендим длинный на обмен 
func sendRefresh(sessions *fakeSessionStore,journal *fakeLoginJournal) *httptest.ResponseRecorder{
	handler := NewHandler(Deps{
		Logger:slog.New(slog.DiscardHandler),
		Hosts:emptyHostStore{},
		LoginJournal:journal,
		Sessions:sessions,
	})
	r := httptest.NewRequest(http.MethodPost,"/api/refresh",strings.NewReader(`{"refresh_token":"old-token"}`))
	r.Header.Set("Content-Type","application/json")
	r.RemoteAddr = "192.0.2.10:50000"
	w := httptest.NewRecorder()
	handler.ServeHTTP(w,signed(r))
	return w
}

//длинный подошел = 200 и новая пара
func TestRefreshSuccess(t *testing.T){
	sessions := &fakeSessionStore{user:users.User{ID:"user-1"}}
	w := sendRefresh(sessions,&fakeLoginJournal{})
	if w.Code != http.StatusOK{t.Fatalf("статус: %d, хотя %d",w.Code,http.StatusOK)}

	var got refreshResponse
	if err := json.Unmarshal(w.Body.Bytes(),&got); err != nil{t.Fatalf("разбор ответа: %v",err)}

	want := fmt.Sprintf(`{"access_token":%q,"refresh_token":%q,"expires_in":300}`,got.AccessToken,got.RefreshToken)
	if body := w.Body.String(); body != want{t.Fatalf("ответ: %s, хотя %s",body,want)}
	if cache := w.Header().Get("Cache-Control"); cache != "no-store"{t.Fatalf("Cache-Control: %q, хотя no-store",cache)}
	if !reflect.DeepEqual(sessions.oldHash,auth.HashToken("old-token")){t.Fatal("в базу ушел не хеш присланного токена")}
	
	session := []sessionRecord{{"user-1",auth.HashToken(got.AccessToken),auth.HashToken(got.RefreshToken)}}
	if !reflect.DeepEqual(sessions.created,session){t.Fatalf("сессии: %+v, хотя %+v",sessions.created,session)}
}

//отказ в обмене
func TestRefreshFailure(t *testing.T){
	tests := []struct{
		name string
		err error
		journalErr error
		status int
		body string
		reuses []reuseRecord
	}{
		//токен неизвестен, просрочен или сессия закрыта
		{"invalid",auth.ErrInvalidToken,nil,http.StatusUnauthorized,"войдите заново\n",nil},
		//похоже на кражу: ответ такой же, но в аудите есть имя и адрес
		{"reused",auth.ErrTokenReused,nil,http.StatusUnauthorized,"войдите заново\n",[]reuseRecord{{"admin","192.0.2.10"}}},
		//аудит не записался: сессия уже закрыта, ответ не меняем
		{"journal_error",auth.ErrTokenReused,errors.New("секрет аудита"),http.StatusUnauthorized,"войдите заново\n",[]reuseRecord{{"admin","192.0.2.10"}}},
		//сбой базы: токен ни при чем, причина наружу не выходит
		{"store_error",errors.New("секрет базы"),nil,http.StatusInternalServerError,"не удалось обновить сессию\n",nil},
	}
	for _,tt := range tests{
		t.Run(tt.name,func(t *testing.T){
			journal := &fakeLoginJournal{err:tt.journalErr}
			w := sendRefresh(&fakeSessionStore{user:users.User{Username:"admin"},err:tt.err},journal)
			
			if w.Code != tt.status{t.Fatalf("статус: %d,хотя %d",w.Code,tt.status)}
			if got := w.Body.String(); got != tt.body{t.Fatalf("ответ: %q,хотя %q",got,tt.body)}
			if !slices.Equal(journal.reuses,tt.reuses){t.Fatalf("аудит: %+v, хотя %+v",journal.reuses,tt.reuses)}
		})
	}
}

//вор отключился без ответа
//запись будет аудит
func TestRefreshReuseClientGone(t *testing.T){
	journal := &fakeLoginJournal{}
	handler := NewHandler(Deps{Logger:slog.New(slog.DiscardHandler),LoginJournal:journal,Sessions:&fakeSessionStore{err:auth.ErrTokenReused}})
	ctx,cancel := context.WithCancel(t.Context())
	cancel()
	r := httptest.NewRequestWithContext(ctx,http.MethodPost,"/api/refresh",strings.NewReader(`{"refresh_token":"old-token"}`))
	r.Header.Set("Content-Type","application/json")

	handler.ServeHTTP(httptest.NewRecorder(),signed(r))
	if len(journal.reuses) != 1{t.Fatalf("повторов в аудите: %d, хотя 1",len(journal.reuses))}
}

//тест выхода
func TestLogout(t *testing.T){
	tests := []struct{
		name string
		header string
		err error
		status int
		body string
		closed [][]byte
	}{
		//сессия закрыта, тела у ответа нет
		{"success","DPoP access-token",nil,http.StatusNoContent,"",[][]byte{auth.HashToken("access-token")}},
		//без токена непонятно, что закрывать
		{"no_token","",nil,http.StatusUnauthorized,"войдите заново\n",nil},
		//сбой базы: сессия жива, об этом надо сказать
		{"store_error","DPoP access-token",errors.New("секрет базы"),http.StatusInternalServerError,"не удалось выйти\n",nil},
	}
	for _,tt := range tests{
		t.Run(tt.name,func(t *testing.T){
			sessions := &fakeSessionStore{err:tt.err}
			handler := NewHandler(Deps{Logger:slog.New(slog.DiscardHandler),Sessions:sessions})
			ctx,cancel := context.WithCancel(t.Context())
			cancel()

			r := httptest.NewRequestWithContext(ctx,http.MethodPost,"/api/logout",nil)
			r.Header.Set("Authorization",tt.header)
			w := httptest.NewRecorder()
			handler.ServeHTTP(w,signed(r))

			if w.Code != tt.status{t.Fatalf("статус: %d, хотя %d",w.Code,tt.status)}
			if got := w.Body.String(); got != tt.body{t.Fatalf("ответ %q, хотя %q",got,tt.body)}
			if !reflect.DeepEqual(sessions.closed,tt.closed){t.Fatalf("закрыто: %x, хотя %x",sessions.closed,tt.closed)}
		})
	}
}