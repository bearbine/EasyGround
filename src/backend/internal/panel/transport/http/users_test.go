package httptransport

import(
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/users"	
)

//вместо базы
type fakeUserStore struct{
	list []users.User
	err error
}

func(s *fakeUserStore) List(ctx context.Context)([]users.User,error){return s.list,s.err}

//======================================================================================

//список учеток
//че видит адм
func TestListUsers(t *testing.T){
	created := time.Date(2026,time.December,24,12,0,0,0,time.UTC)
	disabled := created.Add(time.Hour)
	tests := []struct{
		name string
		store fakeUserStore
		status int
		body string
	}{
		//активная и отключенная
		{"success",fakeUserStore{list:[]users.User{
			{ID:"1",Username:"admin",Role:users.RoleAdmin,CreatedAt:created},
			{ID:"2",Username:"friend",Role:users.RoleUser,CreatedAt:created,DisabledAt:&disabled},
		}},http.StatusOK,`[{"id":"1","username":"admin","role":"admin","created_at":"2026-12-24T12:00:00Z","disabled_at":null,"temp_password_until":null},{"id":"2","username":"friend","role":"user","created_at":"2026-12-24T12:00:00Z","disabled_at":"2026-12-24T13:00:00Z","temp_password_until":null}]`},
		//пустой список это [], а не null
		{"empty",fakeUserStore{},http.StatusOK,"[]"},
		//причина сбоя наружу не выходит
		{"store_error",fakeUserStore{err:errors.New("секрет базы")},http.StatusInternalServerError,"не удалось получить пользователей\n"},
	}
	for _,tt := range tests{
		t.Run(tt.name,func(t *testing.T){
			w := sendAdmin(Deps{Users:&tt.store},http.MethodGet,"/api/users","")
			if w.Code != tt.status{t.Fatalf("статус: %d, хотя %d",w.Code,tt.status)}
			if got := w.Body.String(); got != tt.body{t.Fatalf("ответ: %s, хотя %s",got,tt.body)}
		})
	}
}