package postgres

import (
	"context"
	"testing"
	"time"
	"errors"
	"net/netip"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/auth"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/users"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/audit"
)

//=====================================
//юзер для сессий
func newSessionUser(t *testing.T,ctx context.Context,adminPool,appPool *pgxpool.Pool, name string) users.User{
	t.Helper()
	user,err := NewUserStore(appPool).Create(ctx,name,testPasswordHash,users.RoleUser)
	if err != nil{t.Fatalf("создание юзера: %v",err)}

	t.Cleanup(func(){
		cleanupCtx,cancel := context.WithTimeout(context.Background(),5*time.Second)
		defer cancel()
		//ПОРЯДОК ТУТ ПИЗДЕЦ ВАЖЕН: ТОКЕН БУДЕТ ССЫЛАТЬСЯ НА СЕССИЮ, А СЕССИИ НА ЮЗЕРА
		for _,query := range []string{
			"DELETE FROM public.session_tokens WHERE session_id IN (SELECT id FROM public.sessions WHERE user_id = $1::uuid)",
			"DELETE FROM public.sessions WHERE user_id = $1::uuid",
			"DELETE FROM public.audit_log WHERE username = (SELECT username FROM public.users WHERE id = $1::uuid)",
			"DELETE FROM public.users WHERE id = $1::uuid",
		}{
			if _,err := adminPool.Exec(cleanupCtx,query,user.ID); err != nil{t.Errorf("очистка: %v",err)}
		}
	})

	return user
}

//от кого действие в тесте
func testActor(user users.User) audit.Actor{return audit.Actor{ID:user.ID,Username:user.Username,Addr:netip.MustParseAddr("192.0.2.50")}}

//новая сессия (два токена, у каждого свой вид и срок)
func TestSessionStoreCreate(t *testing.T){
	ctx,adminPool,appPool := testDB(t)
	user := newSessionUser(t,ctx,adminPool,appPool,"session-create")

	_,accessHash := auth.NewToken()
	_,refreshHash := auth.NewToken()
	if err := NewSessionStore(appPool).Create(ctx,user.ID,testPasswordHash,testKeyHash,accessHash,refreshHash); err != nil{t.Fatalf("создание сессии: %v",err)}
	cases := []struct{
		kind string
		hash []byte
		tokenTTL time.Duration
	}{
		//короткий ходит с каждым запросом
		{"access",accessHash,5*time.Minute},
		//длинный нужен только для обновления
		{"refresh",refreshHash,7*24*time.Hour},
	}
	for _,tc := range cases{
		t.Run(tc.kind,func(t *testing.T){
			var kind string
			var tokenTTL,sessionTTL time.Duration
			
			//срок считаю от момента входа
			err := adminPool.QueryRow(ctx,`
				SELECT t.kind, t.expires_at - s.created_at, s.expires_at - s.created_at
				FROM public.session_tokens t
				JOIN public.sessions s ON s.id = t.session_id
				WHERE t.hash = $1 AND s.user_id = $2::uuid
			`,tc.hash,user.ID).Scan(&kind,&tokenTTL,&sessionTTL)
			if err != nil{t.Fatalf("чтение токена: %v",err)}
			if kind != tc.kind{t.Fatalf("вид: %s, хотя %s",kind,tc.kind)}
			if tokenTTL != tc.tokenTTL{t.Fatalf("срок токена: %v, хотя %v",tokenTTL,tc.tokenTTL)}
			if sessionTTL != 30*24*time.Hour{t.Fatalf("срок сессии: %v, хотя 30 дней",sessionTTL)}
		})
	}
}

//сбой на любом из токенов
func TestSessionStoreCreateRollback(t *testing.T){
	ctx,adminPool,appPool := testDB(t)
	user := newSessionUser(t,ctx,adminPool,appPool,"session-rollback")
	store := NewSessionStore(appPool)

	//первая сессия занимает хеш, на нем и сломаются нексты
	_,busyHash := auth.NewToken()
	_,refreshHash := auth.NewToken()
	if err := store.Create(ctx,user.ID,testPasswordHash,testKeyHash,busyHash,refreshHash); err != nil{t.Fatalf("первая сессия: %v",err)}
	_,freeHash := auth.NewToken()
	
	cases := []struct{
		name string
		accessHash,refreshHash []byte
	}{
		//сессия уже записана, а короткий токен нет
		{"access",busyHash,freeHash},
		//записаны сессия и короткий токен, а длинный нет
		{"refresh",freeHash,busyHash},
	}
	for _,tc := range cases{
		t.Run(tc.name,func(t *testing.T){
			err := store.Create(ctx,user.ID,testPasswordHash,testKeyHash,tc.accessHash,tc.refreshHash)
			pgErr,ok := errors.AsType[*pgconn.PgError](err)
			if !ok || pgErr.Code != "23505"{t.Fatalf("ошибка: %v,хотя ждал 23505",err)}

			var sessions,tokens int
			err = adminPool.QueryRow(ctx,`
				SELECT count(DISTINCT s.id), count(t.hash)
				FROM public.sessions s
				LEFT JOIN public.session_tokens t ON t.session_id = s.id
				WHERE s.user_id = $1::uuid
			`,user.ID).Scan(&sessions,&tokens)
			if err != nil{t.Fatalf("подсчет: %v",err)}
			if sessions != 1 || tokens != 2{t.Fatalf("сесии %d, токенов %d, хотя 1 и 2", sessions,tokens)}
		})
	}

}

//по короткому токену находим юзера
func TestSessionStoreFindUser(t *testing.T){
	ctx,adminPool,appPool := testDB(t)
	user := newSessionUser(t,ctx,adminPool,appPool,"session-find")
	store := NewSessionStore(appPool)

	_,accessHash := auth.NewToken()
	_,refreshHash := auth.NewToken()
	if err := store.Create(ctx,user.ID,testPasswordHash,testKeyHash,accessHash,refreshHash); err != nil{t.Fatalf("создание сесии: %v",err)}

	found,err := store.FindUser(ctx,accessHash)
	if err != nil{t.Fatalf("поиск по короткому токену: %v",err)}
	if found.ID != user.ID || found.Username != user.Username || found.Role != user.Role{t.Fatalf("юзер: %+v, хотя %+v",found,user)}

	_,unknownHash := auth.NewToken()
	cases := []struct{
		name string
		hash []byte
	}{
		//длинный только для обновления, в панель по нему нельзя
		{"refresh",refreshHash},
		//такого токена не выдавали
		{"unknown",unknownHash},
	}
	for _,tc := range cases{
		t.Run(tc.name,func(t *testing.T){
			_,err := store.FindUser(ctx,tc.hash)
			if !errors.Is(err,auth.ErrInvalidToken){t.Fatalf("ошибка: %v, хотя ErrInvalidToken",err)}
		})
	}
}

//токен был, но что-то поменялось и дальше тогда не пускаем
func TestSessionStoreRejects(t *testing.T){
	ctx,adminPool,appPool := testDB(t)
	store := NewSessionStore(appPool)

	cases := []struct{
		name string
		change string
	}{
		//короткий токен прожил свои 5 минут
		{"token-expired","UPDATE public.session_tokens SET expires_at = now() WHERE session_id IN (SELECT id FROM public.sessions WHERE user_id = $1::uuid)"},
		//прошли 30 дней сессии
		{"session-expired","UPDATE public.sessions SET created_at = now() - interval '30 days', expires_at = now() WHERE user_id = $1::uuid"},
		//сессию закрыли: выход или кража токена
		{"session-closed","UPDATE public.sessions SET closed_at = now() WHERE user_id = $1::uuid"},
		//админ отключил учетку
		{"user-disabled","UPDATE public.users SET disabled_at = now() WHERE id = $1::uuid"},
	}
	for _,tc := range cases{
		t.Run(tc.name,func(t *testing.T){
			user := newSessionUser(t,ctx,adminPool,appPool,tc.name)
			_,accessHash := auth.NewToken()
			_,refreshHash := auth.NewToken()
			if err := store.Create(ctx,user.ID,testPasswordHash,testKeyHash,accessHash,refreshHash); err != nil{t.Fatalf("создание сессии: %v",err)}
			//сначала токен рабочий, иначе отказ ничего не доказывает
			if _,err := store.FindUser(ctx,accessHash); err != nil{t.Fatalf("рабочий токен: %v",err)}

			if _,err := adminPool.Exec(ctx,tc.change,user.ID); err != nil{t.Fatalf("изменение: %v",err)}
			_,err := store.FindUser(ctx,accessHash)
			if !errors.Is(err,auth.ErrInvalidToken){t.Fatalf("ошибка: %v, хотя ErrInvalidToken",err)}

			_,newAccess := auth.NewToken()
			_,newRefresh := auth.NewToken()
			_,err = store.Refresh(ctx,refreshHash,newAccess,newRefresh)
			if !errors.Is(err,auth.ErrInvalidToken){t.Fatalf("длинный: %v, хотя ErrInvalidToken",err)}
		})
	}
}

//первый обменяли, появился другой
func TestSessionStoreRefresh(t *testing.T){
	ctx,adminPool,appPool := testDB(t)
	user := newSessionUser(t,ctx,adminPool,appPool,"session-refresh")
	store := NewSessionStore(appPool)

	_,accessHash := auth.NewToken()
	_,refreshHash := auth.NewToken()
	if err := store.Create(ctx,user.ID,testPasswordHash,testKeyHash,accessHash,refreshHash); err != nil{t.Fatalf("создание сессии: %v",err)}
	first := refreshHash

	for i := range 2{
		_,newAccess := auth.NewToken()
		_,newRefresh := auth.NewToken()
		owner,err := store.Refresh(ctx,refreshHash,newAccess,newRefresh)
		if err != nil{t.Fatalf("обнова %d: %v",i+1,err)}
		if owner.ID != user.ID{t.Fatalf("обновление %d: юзер %s, хотя %s",i+1,owner.ID,user.ID)}

		found,err := store.FindUser(ctx,newAccess)
		if err != nil{t.Fatalf("новый короткий %d: %v",i+1,err)}
		if found.ID != user.ID{t.Fatalf("новый короткий %d: юзер %s, хотя %s",i+1,found.ID,user.ID)}
		accessHash,refreshHash = newAccess,newRefresh
	}

	_,unknownHash := auth.NewToken()
	cases := []struct{
		name string
		hash []byte
	}{
		//коротким продлить сессию нельзя
		{"access",accessHash},
		//такого токена не выдавали
		{"unknown",unknownHash},
	}
	for _,tc := range cases{
		t.Run(tc.name,func(t *testing.T){
			_,newAccess := auth.NewToken()
			_,newRefresh := auth.NewToken()
			_,err := store.Refresh(ctx,tc.hash,newAccess,newRefresh)
			if !errors.Is(err,auth.ErrInvalidToken){t.Fatalf("ошибка: %v, хотя ErrInvalidToken",err)}
		})
	}
	_,thiefAccess := auth.NewToken()
	_,thiefRefresh := auth.NewToken()
	if _,err := store.Refresh(ctx,first,thiefAccess,thiefRefresh); !errors.Is(err,auth.ErrTokenReused){t.Fatalf("юзаный токен: %v, хотя ErrTokenReused",err)}
}

//тест с кражой, длинный обменяли а потом он пришел еще раз
func TestSessionStoreRefreshReuse(t *testing.T){
	ctx,adminPool,appPool := testDB(t)
	user := newSessionUser(t,ctx,adminPool,appPool,"session-reuse")
	store := NewSessionStore(appPool)

	_,accessHash := auth.NewToken()
	_,refreshHash := auth.NewToken()
	if err := store.Create(ctx,user.ID,testPasswordHash,testKeyHash,accessHash,refreshHash); err != nil{t.Fatalf("создание сессии: %v",err)}

	//первый с чистым обменом
	_,newAccess := auth.NewToken()
	_,newRefresh := auth.NewToken()
	if _,err := store.Refresh(ctx,refreshHash,newAccess,newRefresh); err != nil{t.Fatalf("первый обмен: %v",err)}

	//тут варик будет если токен просрочен то повтор все равно ловим
	if _,err := adminPool.Exec(ctx,"UPDATE public.session_tokens SET expires_at = now() WHERE hash = $1",refreshHash); err != nil{t.Fatalf("срок токена: %v",err)}

	//то же второй раз
	_,thiefAccess := auth.NewToken()
	_,thiefRefresh := auth.NewToken()
	owner,err := store.Refresh(ctx,refreshHash,thiefAccess,thiefRefresh)
	if !errors.Is(err,auth.ErrTokenReused){t.Fatalf("повтор: %v, хотя ErrTokenReused",err)}
	if owner.Username != user.Username{t.Fatalf("овнер: %q, хотя %q",owner.Username,user.Username)}

	//сессия закрыта для двоих
	for _,hash := range [][]byte{accessHash,newAccess,thiefAccess}{
		if _,err := store.FindUser(ctx,hash); !errors.Is(err,auth.ErrInvalidToken){t.Fatalf("короткий после повтора: %v, хотя ErrInvalidToken",err)}
	}

	_,err = store.Refresh(ctx,refreshHash,thiefAccess,thiefRefresh)
	if !errors.Is(err,auth.ErrInvalidToken){t.Fatalf("3 раз: %v, хотя ErrInvalidToken",err)}
}

//выход закрывает сессию. закрывается только своя
func TestSessionStoreClose(t *testing.T){
	ctx,adminPool,appPool := testDB(t)
	user := newSessionUser(t,ctx,adminPool,appPool,"session-close")
	store := NewSessionStore(appPool)

	_,phoneAccess := auth.NewToken()
	_,phoneRefresh := auth.NewToken()
	if err := store.Create(ctx,user.ID,testPasswordHash,testKeyHash,phoneAccess,phoneRefresh); err != nil{t.Fatalf("сессия телефона: %v",err)}
	_,pcAccess := auth.NewToken()
	_,pcRefresh := auth.NewToken()
	if err := store.Create(ctx,user.ID,testPasswordHash,testKeyHash,pcAccess,pcRefresh); err != nil{t.Fatalf("сессия пк: %v",err)}

	//короткий токен просрочен, выйти можно всегда
	if _,err := adminPool.Exec(ctx,"UPDATE public.session_tokens SET expires_at = now() WHERE hash = $1",phoneAccess); err != nil{t.Fatalf("срок токена: %v",err)}

	for i := range 2{if err := store.Close(ctx,phoneAccess); err != nil{t.Fatalf("выход %d: %v",i+1,err)}}

	//мобилка вышла
	_,newAccess := auth.NewToken()
	_,newRefresh := auth.NewToken()
	if _,err := store.Refresh(ctx,phoneRefresh,newAccess,newRefresh); !errors.Is(err,auth.ErrInvalidToken){t.Fatalf("мобилка после выхода: %v, хотя ErrInvalidToken",err)}
	//комп остался
	if _,err := store.FindUser(ctx,pcAccess); err != nil{t.Fatalf("комп после выхода мобилки: %v",err)}
}

//чистка
func TestSessionStoreDeleteEnded(t *testing.T){
	ctx,adminPool,appPool := testDB(t)
	user := newSessionUser(t,ctx,adminPool,appPool,"session-cleanup")
	store := NewSessionStore(appPool)

	cases := []struct{
		name string
		change string
		tokens int
	}{
		//сессией еще пользуются
		{"active","",2},
		//вышел или токен украли
		{"closed","UPDATE public.sessions SET closed_at = now() WHERE id = (SELECT session_id FROM public.session_tokens WHERE hash = $1)",0},
		//прошло 30 дней
		{"expired","UPDATE public.sessions SET created_at = now() - interval '31 days', expires_at = now() - interval '1 day' WHERE id = (SELECT session_id FROM public.session_tokens WHERE hash = $1)",0},
	}
	
	access := make([][]byte,len(cases))
	refresh := make([][]byte,len(cases))
	for i,tc := range cases{
		_,access[i] = auth.NewToken()
		_,refresh[i] = auth.NewToken()
		if err := store.Create(ctx,user.ID,testPasswordHash,testKeyHash,access[i],refresh[i]); err != nil{t.Fatalf("создание сессии: %v",err)}
		if tc.change == ""{continue}
		if _,err := adminPool.Exec(ctx,tc.change,access[i]); err != nil{t.Fatalf("подготовка %s: %v",tc.name,err)}
	}

	deleted,err := store.DeleteEnded(ctx)
	if err != nil{t.Fatalf("чистка: %v",err)}
	if deleted < 2{t.Fatalf("удалено: %d, хотя не меньше 2",deleted)}

	for i,tc := range cases{
		t.Run(tc.name,func(t *testing.T){
			var tokens int
			err := adminPool.QueryRow(ctx,"SELECT count(*) FROM public.session_tokens WHERE hash IN ($1,$2)",access[i],refresh[i]).Scan(&tokens)
			if err != nil{t.Fatalf("чтение токенов: %v",err)}
			if tokens != tc.tokens{t.Fatalf("токенов: %d, хотя %d",tokens,tc.tokens)}
		})
	}
}

//вход проверил старый пароль
//а его прямо щас меняют
//сессия должна подождать смену и не создаться
func TestSessionStoreOldPassword(t *testing.T){
	ctx,adminPool,appPool := testDB(t)
	user := newSessionUser(t,ctx,adminPool,appPool,"session-old-password")

	tx,err := adminPool.Begin(ctx)
	if err != nil{t.Fatalf("начало смены: %v",err)}
	defer func(){_ = tx.Rollback(ctx)}() // на случай если упадет где то по середине как было в прошлый раз
	if _,err := tx.Exec(ctx,"UPDATE public.users SET password_hash = '$argon2id$new' WHERE id = $1::uuid",user.ID); err != nil{t.Fatalf("смена пароля: %v",err)}

	done := make(chan error,1)
	go func(){
		_,accessHash := auth.NewToken()
		_,refreshHash := auth.NewToken()
		done <- NewSessionStore(appPool).Create(ctx,user.ID,testPasswordHash,testKeyHash,accessHash,refreshHash)
	}()
	select{
	case err := <-done:
		t.Fatalf("не подождал смену: %v",err)
	case <-time.After(200*time.Millisecond):
	}

	if err := tx.Commit(ctx); err != nil{t.Fatalf("конец смены: %v",err)}
	if err := <-done; !errors.Is(err,auth.ErrInvalidLogin){t.Fatalf("вход по старому: %v, хотя ErrInvalidLogin",err)}
}