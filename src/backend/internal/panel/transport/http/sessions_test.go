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
}

//=====================================================

//запомнит сессию или ретурним ошибку
func(s *fakeSessionStore) Create(ctx context.Context,userID string, accessHash,refreshHash []byte) error{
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
	handler.ServeHTTP(w,r)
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