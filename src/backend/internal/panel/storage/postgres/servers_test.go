package postgres

import(
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/servers"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/users"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/audit"	
)

//================================================

//чекаю кто какие серверы видит и что порты не повторяются
func TestServerStore(t *testing.T){
	ctx,adminPool,appPool := testDB(t)
	store := NewServerStore(appPool)
	owner := newSessionUser(t,ctx,adminPool,appPool,"server-owner")
	stranger := newSessionUser(t,ctx,adminPool,appPool,"server-stranger")
	admin := users.User{ID:stranger.ID,Role:users.RoleAdmin}
	host,err := NewHostStore(appPool).Create(ctx,hostActor,"server-host")
	if err != nil{t.Fatalf("создание пк: %v",err)}
	t.Cleanup(func(){
		for _,query := range []string{"DELETE FROM public.servers WHERE host_id = $1::uuid","DELETE FROM public.hosts WHERE id = $1::uuid"}{
			if _,err := adminPool.Exec(context.Background(),query,host.ID); err != nil{t.Errorf("очистка: %v",err)}
		}
	})
	spec := servers.Spec{Jar:"paper.jar",Java:21,Memory:4,Cores:2}
	var wg sync.WaitGroup
	for range 5{
		wg.Go(func(){
			if _,err := store.Create(ctx,hostActor,"  мой сервер ",owner.ID,host.ID,spec); err != nil{t.Errorf("создание: %v",err)}
		})
	}
	wg.Wait()

	list,err := store.List(ctx,owner)
	if err != nil || len(list) != 5{t.Fatalf("у хозяина %d, хотя 5, %v",len(list),err)}
	ports := map[int]bool{}
	for _,server := range list{ports[server.Port] = true}
	if len(ports) != 5 || !ports[25565] || !ports[25569]{t.Fatalf("порты: %v, хотя 25565-25569",ports)}

	got,err := store.Get(ctx,owner,list[0].ID)
	if err != nil || got != list[0]{t.Fatalf("свой сервер: %+v %v",got,err)}
	if got.Name != "мой сервер" || got.Owner != owner.Username || got.Host != "server-host" || got.Spec != spec{t.Fatalf("записалось не то: %+v",got)}
	if list,err := store.List(ctx,stranger); err != nil || len(list) != 0{t.Fatalf("чужой видит %d, %v",len(list),err)}
	if _,err := store.Get(ctx,stranger,got.ID); !errors.Is(err,servers.ErrNotFound){t.Fatalf("чужой по ID: %v, хотя ErrNotFound",err)}
	if _,err := store.Get(ctx,admin,got.ID); err != nil{t.Fatalf("админ: %v",err)}
	if _,err := store.Create(ctx,hostActor,"сервер",host.ID,host.ID,spec); !errors.Is(err,servers.ErrNoOwner){t.Fatalf("нет юзера: %v, хотя ErrNoOwner",err)}
	if _,err := store.Create(ctx,hostActor,"сервер",owner.ID,owner.ID,spec); !errors.Is(err,servers.ErrNoHost){t.Fatalf("нет пк: %v, хотя ErrNoHost",err)}
	if _,err := store.Create(ctx,hostActor,"сервер",owner.ID,host.ID,servers.Spec{}); !errors.Is(err,servers.ErrInvalidSpec){t.Fatalf("пустые настройки: %v, хотя ErrInvalidSpec",err)}

	press := func(who users.User,wanted servers.Wanted) error{return store.SetWanted(ctx,hostActor,who,got.ID,wanted)}
	if err := press(stranger,servers.WantRunning); !errors.Is(err,servers.ErrNotFound){t.Fatalf("чужой жмет start: %v, хотя ErrNotFound",err)}
	if err := press(owner,servers.WantRunning); err != nil{t.Fatalf("хозяин жмет start: %v",err)}
	if got,err := store.Get(ctx,owner,got.ID); err != nil || got.Wanted != servers.WantRunning{t.Fatalf("после start: %q %v",got.Wanted,err)}
	if _,err := store.AddAction(ctx,hostActor,stranger,got.ID,audit.ServerCommand,"op vor"); !errors.Is(err,servers.ErrNotFound){t.Fatalf("чужая команда: %v, хотя ErrNotFound",err)}
	if _,err := store.AddAction(ctx,hostActor,owner,got.ID,audit.ServerCommand,"op vova"); err != nil{t.Fatalf("команда хозяина: %v",err)}
	var commands string
	if err := adminPool.QueryRow(ctx,"SELECT string_agg(target, ', ') FROM public.audit_log WHERE event = 'server_command' AND username = $1",hostActor.Username).Scan(&commands); err != nil || commands != "мой сервер: op vova"{t.Fatalf("в аудите %q %v, хотя только op vova",commands,err)}
	
	bigger := spec
	bigger.Memory = 8
	if err := store.SetSettings(ctx,hostActor,got.ID,"хард",bigger); err != nil{t.Fatalf("новые настройки: %v",err)}
	if got,err := store.Get(ctx,owner,got.ID); err != nil || got.Name != "хард" || got.Spec != bigger{t.Fatalf("после настроек: %+v %v",got,err)}
	if err := store.SetSettings(ctx,hostActor,got.ID,"хард",servers.Spec{}); !errors.Is(err,servers.ErrInvalidSpec){t.Fatalf("кривые настройки: %v, хотя ErrInvalidSpec",err)}
	var changes string
	if err := adminPool.QueryRow(ctx,"SELECT string_agg(target, ', ') FROM public.audit_log WHERE event = 'server_settings' AND username = $1",hostActor.Username).Scan(&changes); err != nil || changes != "мой сервер: paper.jar, java 21, 4 гб, ядер 2 -> хард: paper.jar, java 21, 8 гб, ядер 2"{t.Fatalf("в аудите %q %v",changes,err)}
	if err := press(owner,servers.WantRestart); err != nil{t.Fatalf("хозяин жмет restart: %v",err)}
	if err := store.Restarted(ctx,got.ID); err != nil{t.Fatalf("сервер лег: %v",err)}
	if got,err := store.Get(ctx,owner,got.ID); err != nil || got.Wanted != servers.WantRunning{t.Fatalf("после restart: %q %v",got.Wanted,err)}
	if err := press(owner,servers.WantStopped); err != nil{t.Fatalf("хозяин жмет stop: %v",err)}
	if err := store.Restarted(ctx,got.ID); err != nil{t.Fatalf("restart после stop: %v",err)}
	if got,err := store.Get(ctx,owner,got.ID); err != nil || got.Wanted != servers.WantStopped{t.Fatalf("restart перебил stop: %q %v",got.Wanted,err)}
	if err := store.Remove(ctx,got.ID); err != nil{t.Fatalf("удаление: %v",err)}
	if _,err := store.Get(ctx,owner,got.ID); err != nil{t.Fatalf("рабочий пропал: %v",err)}
	if err := press(admin,servers.WantDeleted); err != nil{t.Fatalf("админ удаляет: %v",err)}
	if err := press(owner,servers.WantRunning); !errors.Is(err,servers.ErrNotFound){t.Fatalf("start удаляемого: %v, хотя ErrNotFound",err)}
	if err := store.Remove(ctx,got.ID); err != nil{t.Fatalf("удаление: %v",err)}
	if left,err := store.List(ctx,owner); err != nil || len(left) != 4{t.Fatalf("осталось %d, хотя 4, %v",len(left),err)}
}