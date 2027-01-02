package httptransport

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"log/slog"
	"io"
	"context"
	"strings"
	"time"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/hosts"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/users"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/audit"
)
//подменя хранилища
type emptyHostStore struct{}
//============================
//тест маршрутов не требует постгре
func (emptyHostStore) List(ctx context.Context,limit int,offset int)([]hosts.Host,error){return []hosts.Host{},nil}
//эта подмена исполдьзуется только для проверки чтения
func (emptyHostStore) Create(ctx context.Context,actor audit.Actor,name string)(hosts.Host,error){panic("неожиданный вызов Create у emptyHostStore")}
//получение одного хоста в этой подмене не предусмотрено
func (emptyHostStore) Get(ctx context.Context,id string)(hosts.Host,error){panic("неожиданный вызов Get у emptyHostStore")}
//переименование в этой подмене не предусмотрено
func (emptyHostStore) Rename(ctx context.Context,actor audit.Actor,id string,name string)(hosts.Host,error){panic("вызов Rename у emptyHostStore")}
//удаление в этой подменне не предустромено
func (emptyHostStore) Delete(ctx context.Context,actor audit.Actor,id string)error{panic("неожиданный вызов Delete у emptyHostStore")}
//установка ключа пк в этой подмене нахуй не нужен
func (emptyHostStore) SetKey(ctx context.Context,actor audit.Actor,id string,key []byte) error{panic("вызов SetKey у emptyHostStore")}

//проверяет маршруты через тот же обработчик
//котоырй потом подключи к хттпсерверу
func TestRoutes(t *testing.T){
	//в тестах маршрутов отбрасываем логи что бы не засорять вывод
	logger := slog.New(slog.NewTextHandler(io.Discard,nil))
	handler := NewHandler(Deps{Logger:logger,Hosts:emptyHostStore{}})

	//каждый елемент описывает отдельную проверку
	tests := []struct {
		name string
		method string
		path string
		status int
	}{
		{"health", http.MethodGet,"/healthz",http.StatusOK},
		{"wrong_method", http.MethodPost, "/healthz",http.StatusMethodNotAllowed},
		{"not_found",http.MethodGet,"/unknown",http.StatusNotFound},
	}

	for _, tt := range tests{
		t.Run(tt.name, func(t *testing.T) {
			//делаем запрос без тема и записываем в память
			r := httptest.NewRequest(tt.method, tt.path, nil)
			w := httptest.NewRecorder()
			handler.ServeHTTP(w,signed(r))

			if w.Code != tt.status {
				t.Fatalf("статус: получил %d, хотя %d", w.Code, tt.status)
			}
		})
	}
}

//в войденную панель каждый запрос идет с токеном
func loggedInHandler(logger *slog.Logger,store HostStore) http.Handler{
		handler := NewHandler(Deps{Logger:logger,Hosts:store,Sessions:&fakeSessionStore{user:users.User{Role:users.RoleAdmin}}})
	return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		r.Header.Set("Authorization","DPoP access-token")
		handler.ServeHTTP(w,signed(r))
	})
}

//без токена закрыто все
func TestRoutesRequireLogin(t *testing.T){
	handler := NewHandler(Deps{Logger:slog.New(slog.DiscardHandler),Hosts:emptyHostStore{},Sessions:&fakeSessionStore{}})
	tests := []struct{
		method string
		path string
	}{
		{http.MethodGet,"/api/hosts"},
		{http.MethodPost,"/api/hosts"},
		{http.MethodGet,"/api/hosts/1"},
		{http.MethodPatch,"/api/hosts/1"},
		{http.MethodDelete,"/api/hosts/1"},
		{http.MethodGet,"/api/unknown"},
	}
	for _,tt := range tests{
		t.Run(tt.method+tt.path,func(t *testing.T){
			w := httptest.NewRecorder()
			handler.ServeHTTP(w,signed(httptest.NewRequest(tt.method,tt.path,nil)))
			if w.Code != http.StatusUnauthorized{t.Fatalf("статус: %d, хотя %d",w.Code,http.StatusUnauthorized)}
		})
	}
}

//после входа смотрю на роль
func TestRoutesRequireAdmin(t *testing.T){
	tests := []struct{
		name string
		role users.Role
		status int
		body string
	}{
		{"admin",users.RoleAdmin,http.StatusOK,"[]"},
		//вошел, но прав нет: 403, а не 401, входить заново бесполезно
		{"user",users.RoleUser,http.StatusForbidden,"недостаточно прав\n"},
		//роль потерялась из-за ошибки в коде: тоже не пускаем
		{"empty","",http.StatusForbidden,"недостаточно прав\n"},
	}
	for _,tt := range tests{
		t.Run(tt.name,func(t *testing.T){
			sessions := &fakeSessionStore{user:users.User{Role:tt.role}}
			handler := NewHandler(Deps{Logger:slog.New(slog.DiscardHandler),Hosts:emptyHostStore{},Sessions:sessions})
			r := httptest.NewRequest(http.MethodGet,"/api/hosts",nil)
			r.Header.Set("Authorization","DPoP access-token")
			w := httptest.NewRecorder()
			
			handler.ServeHTTP(w,signed(r))
			if w.Code != tt.status{t.Fatalf("статус: %d, хотя %d",w.Code,tt.status)}
			if got := w.Body.String(); got != tt.body{t.Fatalf("ответ: %q, хотя %q",got,tt.body)}
		})
	}
}

//шлет запрос от админа в депс только то, что нужно тесту
func sendAdmin(deps Deps,method,path,body string) *httptest.ResponseRecorder{
	deps.Logger = slog.New(slog.DiscardHandler)
	deps.Sessions = &fakeSessionStore{user:users.User{ID:"admin-1",Role:users.RoleAdmin}}
	
	r := httptest.NewRequest(method,path,strings.NewReader(body))
	r.Header.Set("Content-Type","application/json")
	r.Header.Set("Authorization","DPoP access-token")
	w := httptest.NewRecorder()
	NewHandler(deps).ServeHTTP(w,signed(r))

	return w
}

//шлет запрос, для хостов
func sendHost(store HostStore,method,path,body string) *httptest.ResponseRecorder{return sendAdmin(Deps{Hosts:store},method,path,body)}

//с темп паролем закрыто все
func TestRoutesRequireOwnPassword(t *testing.T){
	until := time.Now().Add(time.Hour)
	sessions := &fakeSessionStore{user:users.User{Role:users.RoleAdmin,TempPasswordUntil:&until}}
	handler := NewHandler(Deps{Logger:slog.New(slog.DiscardHandler),Hosts:emptyHostStore{},Sessions:sessions})
	r := httptest.NewRequest(http.MethodGet,"/api/hosts",nil)
	r.Header.Set("Authorization","DPoP access-token")
	w := httptest.NewRecorder()

	handler.ServeHTTP(w,signed(r))
	if w.Code != http.StatusForbidden{t.Fatalf("статус: %d, хотя %d",w.Code,http.StatusForbidden)}
	if got := w.Body.String(); got != "сначала смените пароль\n"{t.Fatalf("ответ: %q, хотя сначала смените пароль",got)}
}


//обычный юзер везде должен получить 403
func TestRoutesAdminOnly(t *testing.T){
	sessions := &fakeSessionStore{user:users.User{Role:users.RoleUser}}
	handler := NewHandler(Deps{Logger:slog.New(slog.DiscardHandler),Sessions:sessions})

	for _,route := range []string{
		"GET /api/hosts",
		"POST /api/hosts",
		"GET /api/hosts/1",
		"PATCH /api/hosts/1",
		"DELETE /api/hosts/1",
		"PUT /api/hosts/1/key",
		"GET /api/users",
		"POST /api/users",
		"POST /api/users/1/disable",
		"POST /api/users/1/enable",
		"POST /api/users/1/password",
		"POST /api/servers",
		"DELETE /api/servers/1",
		"PUT /api/servers/1/settings",
		"GET /api/audit",
	}{
		method,path,_ := strings.Cut(route," ")
		r := httptest.NewRequest(method,path,nil)
		r.Header.Set("Authorization","DPoP access-token")
		w := httptest.NewRecorder()

		handler.ServeHTTP(w,signed(r))
		if w.Code != http.StatusForbidden || w.Body.String() != "недостаточно прав\n"{t.Errorf("%s: %d %q",route,w.Code,w.Body.String())}
	}
}