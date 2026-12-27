package httptransport

import(
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/auth"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/servers"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/servers/console"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/users"
)

type consoleStore struct{ServerStore}
func (consoleStore) Get(ctx context.Context,viewer users.User,id string)(servers.Server,error){return servers.Server{ID:id},nil}

type consoleSessions struct{
	SessionStore
	disabled atomic.Bool
}
func (s *consoleSessions) FindUser(ctx context.Context,accessHash []byte)(users.User,error){
	if s.disabled.Load(){return users.User{},auth.ErrInvalidToken}
	return users.User{},nil
}

//одна консоль
type consoleRunner struct{
	servers.Runner
	console *console.Console
}
func (r consoleRunner) Console(ctx context.Context,id string,after int64)(<-chan console.Line,error){return r.console.Watch(ctx,after),nil}

type screen struct{
	*httptest.ResponseRecorder
	got chan string
}
func (s screen) Write(text []byte)(int,error){s.got <- string(text);return len(text),nil}

//=============================================

//вьюер видит строки сразу
func TestWatchConsole(t *testing.T){
	synctest.Test(t,func(t *testing.T){
		survival,sessions := console.New(),&consoleSessions{}
		closing,turnOff := context.WithCancel(t.Context())
		handler := watchConsole(consoleStore{},sessions,func(string) servers.Runner{return consoleRunner{console:survival}},closing,slog.New(slog.DiscardHandler))

		//открываю консоль
		open := func() chan string{
			w := screen{httptest.NewRecorder(),make(chan string,1000)}
			go func(){
				defer close(w.got)
				handler.ServeHTTP(w,httptest.NewRequestWithContext(t.Context(),http.MethodGet,"/api/servers/1/console",nil))
			}()
			<-w.got//консоль открыта
			return w.got
		}
		
		closed := func(got chan string) bool{
			time.Sleep(time.Minute)
			for len(got) > 0{<-got}
			select{
			case _,ok := <-got:
				return !ok
			default:
				return false
			}
		}

		got := open()
		survival.Write("vova зашел")
		if text := <-got; text != "id: 1\ndata: vova зашел\n\n"{t.Fatalf("вьюер видит %q",text)}
		if closed(got){t.Fatal("консоль закрылась сама")}

		//юзера отключили, пока он смотрел
		sessions.disabled.Store(true)
		if !closed(got){t.Fatal("юзера отключили, а консоль открыта")}

		//панель выключают
		sessions.disabled.Store(false)
		got = open()
		turnOff()
		if !closed(got){t.Fatal("панель выключают, а консоль держит")}
	})
}