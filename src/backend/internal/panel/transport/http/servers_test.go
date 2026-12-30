package httptransport

import(
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/audit"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/servers"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/users"	
	"github.com/bearbine/EasyGround/src/backend/internal/panel/servers/watcher"
)

type fakeServerStore struct{
	viewer string //кто спросил
	created int //скок создали
	wanted servers.Wanted //какую кнопку нажали
}

type fakeWatcher struct{woken string} //кого разбудили
func(w *fakeWatcher) Seen(id string)(watcher.Seen,bool){return watcher.Seen{},false}
func(w *fakeWatcher) Wake(id string){w.woken = id}

func(s *fakeServerStore) Create(ctx context.Context,actor audit.Actor,name,ownerID,hostID string,spec servers.Spec)(string,error){
	s.created++
	return "server-1",nil
}
func(s *fakeServerStore) List(ctx context.Context,viewer users.User)([]servers.Server,error){
	s.viewer = viewer.ID
	return nil,nil
}
func(s *fakeServerStore) Get(ctx context.Context,viewer users.User,id string)(servers.Server,error){
	s.viewer = viewer.ID
	return servers.Server{},servers.ErrNotFound
}
func(s *fakeServerStore) SetWanted(ctx context.Context,actor audit.Actor,viewer users.User,id string,wanted servers.Wanted) error{
	s.viewer,s.wanted = viewer.ID,wanted
	return nil
}
func(s *fakeServerStore) AddAction(ctx context.Context,actor audit.Actor,viewer users.User,id string,event audit.Event,what string)(servers.Server,error){return servers.Server{ID:id},nil}

func(s *fakeServerStore) SetSettings(ctx context.Context,actor audit.Actor,id,name string,spec servers.Spec) error{
	s.created++
	return nil
}
//============================================================

//юзер смотрит, адм создает
func TestServerRights(t *testing.T){
	body := `{"name":"сервер","owner_id":"1","host_id":"2","jar":"paper.jar","java":21,"memory":4,"cores":2}`
	settings := `{"name":"сервер","jar":"paper.jar","java":21,"memory":64,"cores":2}`
	tests := []struct{
		name string
		role users.Role
		method string
		path string
		body string
		status int
		created int
	}{
		//юзер смотрит
		{"user_list",users.RoleUser,http.MethodGet,"/api/servers","",http.StatusOK,0},
		{"user_get",users.RoleUser,http.MethodGet,"/api/servers/1","",http.StatusNotFound,0},
		
		//юзер пробует дать себе больше памяти, нельзя
		{"user_settings",users.RoleUser,http.MethodPut,"/api/servers/1/settings",settings,http.StatusForbidden,0},
		{"admin_settings",users.RoleAdmin,http.MethodPut,"/api/servers/1/settings",settings,http.StatusNoContent,1},
		//мало памяти, до базы не доходит
		{"bad_settings",users.RoleAdmin,http.MethodPut,"/api/servers/1/settings",strings.Replace(settings,"64","1",1),http.StatusBadRequest,0},
		//юзер пробует создать, нельзя
		{"user_create",users.RoleUser,http.MethodPost,"/api/servers",body,http.StatusForbidden,0},
		{"admin_create",users.RoleAdmin,http.MethodPost,"/api/servers",body,http.StatusCreated,1},
		//кривой файл, до базы не доходит
		{"bad_spec",users.RoleAdmin,http.MethodPost,"/api/servers",strings.Replace(body,"paper.jar","../evil.jar",1),http.StatusBadRequest,0},
		//лишнее поле, пытается подсунуть свою команду
		{"extra_field",users.RoleAdmin,http.MethodPost,"/api/servers",strings.Replace(body,`"java"`,`"command":"rm","java"`,1),http.StatusBadRequest,0},
	}
	for _,tt := range tests{
		t.Run(tt.name,func(t *testing.T){
			store := &fakeServerStore{}
			handler := NewHandler(Deps{Logger:slog.New(slog.DiscardHandler),Servers:store,Sessions:&fakeSessionStore{user:users.User{ID:"viewer-1",Role:tt.role}}})
			r := httptest.NewRequest(tt.method,tt.path,strings.NewReader(tt.body))
			r.Header.Set("Content-Type","application/json")
			r.Header.Set("Authorization","DPoP access-token")
			w := httptest.NewRecorder()

			handler.ServeHTTP(w,signed(r))
			if w.Code != tt.status{t.Fatalf("статус: %d, хотя %d, ответ %s",w.Code,tt.status,w.Body)}
			if store.created != tt.created{t.Fatalf("создано: %d, хотя %d",store.created,tt.created)}
			if tt.method == http.MethodGet && store.viewer != "viewer-1"{t.Fatalf("смотрит %q, хотя viewer-1",store.viewer)}
		})
	}
}


//start и stop можно юзеру, удалить ток админу
func TestServerButtons(t *testing.T){
	tests := []struct{
		name string
		role users.Role
		method string
		path string
		status int
		wanted servers.Wanted
	}{
		{"user_start",users.RoleUser,http.MethodPost,"/api/servers/server-1/start",http.StatusAccepted,servers.WantRunning},
		{"user_stop",users.RoleUser,http.MethodPost,"/api/servers/server-1/stop",http.StatusAccepted,servers.WantStopped},
		{"user_delete",users.RoleUser,http.MethodDelete,"/api/servers/server-1",http.StatusForbidden,""},
		{"admin_delete",users.RoleAdmin,http.MethodDelete,"/api/servers/server-1",http.StatusAccepted,servers.WantDeleted},
		{"user_restart",users.RoleUser,http.MethodPost,"/api/servers/server-1/restart",http.StatusAccepted,servers.WantRestart},
	}
	for _,tt := range tests{
		t.Run(tt.name,func(t *testing.T){
			store,watcher := &fakeServerStore{},&fakeWatcher{}
			handler := NewHandler(Deps{Logger:slog.New(slog.DiscardHandler),Servers:store,Watcher:watcher,Sessions:&fakeSessionStore{user:users.User{ID:"viewer-1",Role:tt.role}}})
			r := httptest.NewRequest(tt.method,tt.path,nil)
			r.Header.Set("Authorization","DPoP access-token")
			w := httptest.NewRecorder()

			handler.ServeHTTP(w,signed(r))
			if w.Code != tt.status || store.wanted != tt.wanted{t.Fatalf("статус %d, кнопка %q, хотя %d %q",w.Code,store.wanted,tt.status,tt.wanted)}
			if woke := watcher.woken == "server-1"; woke != (tt.wanted != ""){t.Fatalf("разбудили %q",watcher.woken)}
		})
	}
}