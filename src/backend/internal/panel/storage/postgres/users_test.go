package postgres

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
	"slices"
	"net/netip"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/users"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/auth"	
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5"
)

//корректный по формату хеш для вставок в тестах
const testPasswordHash = "$argon2id$v=19$m=65536,t=3,p=4$c2FsdHNhbHRzYWx0c2FsdA$aGhoaGhoaGhoaGhoaGhoaGhoaGhoaGhoaGhoaGhoaGg"

//==================================================
//проверяем ограничения таблицы юзеров под прикладой ролью
//23514б 23505 (check, repeat unique name)
func TestUsersConstraints(t *testing.T){
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	appPool := openTestDB(t,ctx,"TEST_APP_DATABASE_URL","easyground_app")
	insert := func(username, hash, role string) string{return "INSERT INTO public.users (username, password_hash, role) VALUES (" +username + ", '" + hash + "', '" + role + "')"}
	cases := []struct{
		name string
		query string
		code string
	}{
		//контрольный случай: правильная учетка обязана вставиться
		{"valid_user", insert("'valid-user'", testPasswordHash, "user"), ""},
		//заглавные буквы запрещены: admin и Admin не должны быть разными
		{"username_uppercase", insert("'Admin'", testPasswordHash, "user"), "23514"},
		//кириллическая а вместо латинской: двойник admin
		{"username_cyrillic", insert(`U&'\0430dmin'`, testPasswordHash, "user"), "23514"},
		//слишком короткое имя
		{"username_short", insert("'ab'", testPasswordHash, "user"), "23514"},
		//слишком длинное имя, 33 символа
		{"username_long", insert("repeat('a', 33)", testPasswordHash, "user"), "23514"},
		//пробел внутри имени
		{"username_space", insert("'ad min'", testPasswordHash, "user"), "23514"},
		//открытый пароль вместо хеша база не принимает
		{"password_plaintext", insert("'plain-user'", "hunter2", "user"), "23514"},
		//неизвестная роль
		{"role_unknown", insert("'root-user'", testPasswordHash, "root"), "23514"},
		//одно имя дважды: вторая вставка нарушает UNIQUE
		{"username_duplicate",
			insert("'dup-user'", testPasswordHash, "user") + "; " +
			insert("'dup-user'", testPasswordHash, "user"), "23505"},
	}
	for _,tc := range cases{t.Run(tc.name,func(t *testing.T){assertSQLState(t,ctx,appPool,tc.query,tc.code)})}
}

//проверяем создание юзера через сторедж под прикладной ролью
//и что повтор имени ретурнит доменную ошибку а не рав 23505
func TestUserStoreCreate(t *testing.T){
	ctx,adminPool,appPool := testDB(t)

	store := NewUserStore(appPool)
	//заглавыные на входе
	// сторедж ОБЯЗАН привести к нижнему регистру
	user,err := store.Create(ctx,"Store-Test-User",testPasswordHash,users.RoleUser)
	if err != nil{t.Fatalf("создание юзера: %v",err)}
	//удаляем учетку созаднную в тесте
	defer func(){
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(),5*time.Second)
		defer cleanupCancel()
		if _,err := adminPool.Exec(cleanupCtx, "DELETE FROM public.users WHERE id = $1::uuid", user.ID); err != nil{t.Errorf("удаление тестового юзера: %v",err)}
	}()
	
	//активная учетка
	if user.ID == ""{t.Fatal("ID созданного юзера не заполнен")}
	if user.Username != "store-test-user"{t.Fatalf("имя: получил %q, ожидал store-test-user",user.Username)}
	if user.Role != users.RoleUser{t.Fatalf("роль: получил %q, ожидал user",user.Role)}
	if user.CreatedAt.IsZero(){t.Fatal("время создания юзера не заполнено")}
	if user.DisabledAt != nil{t.Fatal("новая учетка не должна быть заблокирована")}

	//то же имя в другом регистре будет уже дублем
	_,err = store.Create(ctx,"STORE-TEST-USER",testPasswordHash,users.RoleUser)
	if !errors.Is(err,users.ErrUsernameTaken){t.Fatalf("дубль имени: %v, хотя ErrUsernameTaken",err)}
}
//хранилище отклоняет плохие данные и не глотает ошибки
//ни один случай не создаст строку
func TestUserStoreCreateRejectsInvalid(t *testing.T){
	ctx,cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	//прикладная роль
	appPool := openTestDB(t,ctx,"TEST_APP_DATABASE_URL","easyground_app")

	store := NewUserStore(appPool)

	cases := []struct{
		name string
		username string
		hash string
		role users.Role
		wantErr error //хочу ошибку
		wantCode string //хочу код
	}{
		//имя с кропкой отсекаем на начале
		{"invalid_username","ad.min",testPasswordHash,users.RoleUser,users.ErrInvalidUsername,""},
		//роль в обход констант
		{"invalid_role","reject-role",testPasswordHash,users.Role("root"),users.ErrInvalidRole,""},
		//открытый пароль режет CHECK базы: ошибка обязана дойти до вызывающего
		{"plaintext_hash","reject-hash","hunter2",users.RoleUser,nil,"23514"},
	}
	for _,tc := range cases{
		t.Run(tc.name,func(t *testing.T){
			user,err := store.Create(ctx,tc.username,tc.hash,tc.role)
			if err == nil{t.Fatalf("ожидал ошибку а учетка создана: %q",user.ID)}
			if user.ID != ""{t.Fatalf("при ошибке вернулся непустой юзер %q",user.ID)}
			if tc.wantErr != nil && !errors.Is(err,tc.wantErr){t.Fatalf("получил %v, ожидал %v",err,tc.wantErr)}
			//%w сохраняет исходную ошибку поэтому код виден сквозь
			if tc.wantCode != ""{
				pgErr,ok := errors.AsType[*pgconn.PgError](err)
				if !ok || pgErr.Code != tc.wantCode{t.Fatalf("получил %v,ожидал SQLSTATE %s",err,tc.wantCode)}
			}
		})
	}
}

//проверяем получение учетки и хеша по имени для входа
//имя на входе в другом регистре ищется по нормализованному
func TestUserStoreGetCredentials(t *testing.T){
	ctx,adminPool,appPool := testDB(t)

	store := NewUserStore(appPool)
	//готовим учетку уже проверенным Create
	created,err := store.Create(ctx,"creds-test-user", testPasswordHash,users.RoleAdmin)
	if err != nil{t.Fatalf("создание юзера: %v",err)}
	//удаляем учетку созаднную в тесте
	defer func(){
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(),5*time.Second)
		defer cleanupCancel()
		if _,err := adminPool.Exec(cleanupCtx, "DELETE FROM public.users WHERE id = $1::uuid", created.ID); err != nil{t.Errorf("удаление тестового юзера: %v",err)}
	}()

	//найденная учетка совпадает с созданной, хеш отдан отдельно тут
	user,hash,err := store.GetCredentials(ctx,"CREDS-TEST-USER")
	if err != nil{t.Fatalf("получение учетных данных: %v",err)}
	if user.ID != created.ID{t.Fatalf("ID: получил %q, хотя %q",user.ID,created.ID)}
	if user.Username != "creds-test-user"{t.Fatalf("имя получид %q, хотя creds-test-user",user.Username)}
	if user.Role != users.RoleAdmin{t.Fatalf("роль получена %q, хотя admin",user.Role)}
	if !user.CreatedAt.Equal(created.CreatedAt){t.Fatalf("время создания получено %v, хотя %v",user.CreatedAt, created.CreatedAt)}
	if user.DisabledAt != nil{t.Fatal("учетка не должна быть заблоченой")}
	if hash != testPasswordHash{t.Fatal("хеш пароля не совпал с сейвов")}

	_,hash,err = store.GetCredentials(ctx,"missing-user")
	if !errors.Is(err,users.ErrNotFound){t.Fatalf("мисс нейм получено %v, хотя ErrNotFound",err)}
	if hash != ""{t.Fatalf("для мисс имени ретурнится непустой хеш")}

	_,_,err = store.GetCredentials(ctx,":ad.min")
	if !errors.Is(err,users.ErrInvalidUsername){t.Fatalf("мисс имя получено %v, хотя ErrInvalidUsername",err)}
}

//список по алфавиту
func TestUserStoreList(t *testing.T){
	ctx,adminPool,appPool := testDB(t)
	//создаю не по алфавиту
	second := newSessionUser(t,ctx,adminPool,appPool,"list-test-b")
	first := newSessionUser(t,ctx,adminPool,appPool,"list-test-a")
	if _,err := adminPool.Exec(ctx,"UPDATE public.users SET disabled_at = now() WHERE id = $1::uuid",second.ID); err != nil{t.Fatalf("отключение: %v",err)}

	list,err := NewUserStore(appPool).List(ctx)
	if err != nil{t.Fatalf("список: %v",err)}
	
	list = slices.DeleteFunc(list,func(user users.User)bool{return !strings.HasPrefix(user.Username,"list-test-")})
	if len(list) != 2{t.Fatalf("учеток: %d, хотя 2",len(list))}
	if list[0].ID != first.ID || list[1].ID != second.ID{t.Fatalf("порядок: %s, %s",list[0].Username,list[1].Username)}
	if list[0].Role != users.RoleUser || !list[0].CreatedAt.Equal(first.CreatedAt){t.Fatalf("учетка: %+v, хотя %+v",list[0],first)}
	if list[0].DisabledAt != nil{t.Fatal("первая учетка активна, а в списке отключена")}
	if list[1].DisabledAt == nil{t.Fatal("вторая учетка отключена, а в списке активна")}
}

//временный пасс = 3 дня, постоянный = без
func TestUserStoreCreateTemporary(t *testing.T){
	ctx,adminPool,appPool := testDB(t)
	store := NewUserStore(appPool)

	permament := newSessionUser(t,ctx,adminPool,appPool,"temp-test-permanent")
	if permament.TempPasswordUntil != nil{t.Fatalf("постоянный пароль получил срок: %v",permament.TempPasswordUntil)}

	temporary,err := store.CreateTemporary(ctx,testActor(permament),"temp-test-user",testPasswordHash,users.RoleUser)
	if err != nil{t.Fatalf("создание с временным паролем: %v",err)}
	defer func(){
		if _,err := adminPool.Exec(ctx,"DELETE FROM public.sessions WHERE user_id = $1::uuid",temporary.ID); err != nil{t.Errorf("удаление тестовых сессий: %v",err)}
		if _,err := adminPool.Exec(ctx,"DELETE FROM public.users WHERE id = $1::uuid",temporary.ID); err != nil{t.Errorf("удаление тестового юзера: %v",err)}
	}()
	if temporary.TempPasswordUntil == nil{t.Fatal("у временного пароля нет срока")}
	user,_,err := store.GetCredentials(ctx,"temp-test-user")
	if err != nil{t.Fatalf("получение учетный данных: %v",err)}
	if user.TempPasswordUntil == nil{t.Fatal("при входе срок потерялся")}
	if ttl := temporary.TempPasswordUntil.Sub(temporary.CreatedAt); ttl != 3*24*time.Hour{t.Fatalf("срок: %v, хотя 72часа",ttl)}
	
	//при каждом запросе с токеном
	sessions := NewSessionStore(appPool)
	_,accessHash := auth.NewToken()
	_,refreshHash := auth.NewToken()
	if err := sessions.Create(ctx,temporary.ID,testPasswordHash,testKeyHash,accessHash,refreshHash); err != nil{t.Fatalf("создание сессии: %v",err)}
	user,err = sessions.FindUser(ctx,accessHash)
	if err != nil{t.Fatalf("поиск по токену: %v",err)}
	if user.TempPasswordUntil == nil{t.Fatal("при проверке токена срок потерялся")}
}

//меняем пароль с мобилки а комп должен вылететь
//тот кто вызвал смену остаться должен
func TestUserStoreChangePassword(t *testing.T){
	ctx,adminPool,appPool := testDB(t)
	user := newSessionUser(t,ctx,adminPool,appPool,"change-test-user")
	other := newSessionUser(t,ctx,adminPool,appPool,"change-test-other")

	if _,err := adminPool.Exec(ctx,"UPDATE public.users SET temp_password_until = now() + interval '1 day' WHERE id = $1::uuid",user.ID); err != nil{t.Fatalf("темповый пароль: %v",err)}

	sessions := NewSessionStore(appPool)
	enter := func(userID string)[]byte{
		_,accessHash := auth.NewToken()
		_,refreshHash := auth.NewToken()
		if err := sessions.Create(ctx,userID,testPasswordHash,testKeyHash,accessHash,refreshHash); err != nil{t.Fatalf("создание сессии: %v",err)}
		
		return accessHash
	}
	phone,pc,foreign := enter(user.ID),enter(user.ID),enter(other.ID)

	store := NewUserStore(appPool)
	newHash := "$argon2id$new"
	if err := store.ChangePassword(ctx,testActor(user),testPasswordHash,newHash,phone); err != nil{t.Fatalf("смена пароля: %v",err)}
	if err := store.ChangePassword(ctx,testActor(user),testPasswordHash,"$argon2id$thief",pc); !errors.Is(err,auth.ErrInvalidLogin){t.Fatalf("смена по старому паролю: %v, хотя ErrInvalidLogin",err)}
	
	//пароль новый и постоянный
	changed,hash,err := store.GetCredentials(ctx,"change-test-user")
	if err != nil{t.Fatalf("получение учетный данных: %v",err)}
	if hash != newHash{t.Fatalf("хеш: %q, хотя %q",hash,newHash)}
	if changed.TempPasswordUntil != nil{t.Fatal("пароль остался темповым")}
	if _,err := sessions.FindUser(ctx,phone); err != nil{t.Fatalf("телефон вылетел: %v",err)}
	if _,err := sessions.FindUser(ctx,pc); !errors.Is(err,auth.ErrInvalidToken){t.Fatalf("комп: %v, хотя ErrInvalidToken",err)}
	if _,err := sessions.FindUser(ctx,foreign); err != nil{t.Fatalf("чужая сессия закрылась: %v",err)}
}

//отключение должно выкидывать сразу
//токены умирают
func TestUserStoreSetDisabled(t *testing.T){
	ctx,adminPool,appPool := testDB(t)
	admin := newSessionUser(t,ctx,adminPool,appPool,"disable-test-admin")
	user := newSessionUser(t,ctx,adminPool,appPool,"disable-test-user")

	sessions := NewSessionStore(appPool)
	_,accessHash := auth.NewToken()
	_,refreshHash := auth.NewToken()
	if err := sessions.Create(ctx,user.ID,testPasswordHash,testKeyHash,accessHash,refreshHash);
	err != nil{t.Fatalf("создание сессии: %v",err)}

	store := NewUserStore(appPool)
	disabledAt := func() *time.Time{
		t.Helper()
		found,_,err := store.GetCredentials(ctx,"disable-test-user")
		if err != nil{t.Fatalf("получение учетки: %v",err)}

		return found.DisabledAt
	}

	if err := store.SetDisabled(ctx,testActor(admin),user.ID,true); err != nil{t.Fatalf("отключение: %v",err)}
	first := disabledAt()
	if first == nil{t.Fatal("учетка осталась активной")}
	if err := store.SetDisabled(ctx,testActor(admin),user.ID,true); err != nil{t.Fatalf("повторное отключение: %v",err)}
	if again := disabledAt(); again == nil || !again.Equal(*first){t.Fatalf("время отключения: %v, хотя %v",again,first)}
	if err := store.SetDisabled(ctx,testActor(admin),user.ID,false); err != nil{t.Fatalf("включение: %v",err)}
	if disabledAt() != nil{t.Fatal("учетка осталась отключенной")}
	if _,err := sessions.FindUser(ctx,accessHash); !errors.Is(err,auth.ErrInvalidToken){t.Fatalf("старый токен: %v, хотя ErrInvalidToken",err)}
	if err := store.SetDisabled(ctx,testActor(admin),strings.ToUpper(admin.ID),true); !errors.Is(err,users.ErrSelfDisable){t.Fatalf("сам себя: %v, хотя ErrSelfDisable",err)}
	
	for _,id := range []string{"00000000-0000-0000-0000-000000000000","not-a-uuid"}{
		if err := store.SetDisabled(ctx,testActor(admin),id,true); !errors.Is(err,users.ErrNotFound){t.Fatalf("%s: %v, хотя ErrNotFound",id,err)}
	}
}

//два админа отключают друг друга
//ОДИН ДОЛЖЕН ОСТАТЬСЯ
func TestUserStoreSetDisabledRace(t *testing.T){
	ctx,adminPool,appPool := testDB(t)
	first := newSessionUser(t,ctx,adminPool,appPool,"race-test-first")
	second := newSessionUser(t,ctx,adminPool,appPool,"race-test-second")
	store := NewUserStore(appPool)

	for range 20{
		results := make(chan error,2)
		go func(){results <- store.SetDisabled(ctx,testActor(first),second.ID,true)}()
		go func(){results <- store.SetDisabled(ctx,testActor(second),first.ID,true)}()

		failed := 0
		for range 2{
			err := <-results
			if err == nil{continue}
			if !errors.Is(err,users.ErrActorDisabled){t.Fatalf("ошибка: %v, хотя ErrActorDisabled",err)}
			failed++
		}
		if failed != 1{t.Fatalf("отказов: %d, хотя 1",failed)}
		if _,err := adminPool.Exec(ctx,"UPDATE public.users SET disabled_at = NULL WHERE id IN ($1::uuid, $2::uuid)",first.ID,second.ID); err != nil{t.Fatalf("включаем обоих: %v",err)}
	}
}

//забыл пароль
func TestUserStoreResetPassword(t *testing.T){
	ctx,adminPool,appPool := testDB(t)
	admin := newSessionUser(t,ctx,adminPool,appPool,"reset-test-admin")
	user := newSessionUser(t,ctx,adminPool,appPool,"reset-test-user")

	sessions := NewSessionStore(appPool)
	_,accessHash := auth.NewToken()
	_,refresHash := auth.NewToken()
	if err := sessions.Create(ctx,user.ID,testPasswordHash,testKeyHash,accessHash,refresHash); err != nil{t.Fatalf("создание сессии: %v",err)}
	
	store := NewUserStore(appPool)
	newHash := "$argon2id$reset"
	if err := store.ResetPassword(ctx,testActor(admin),user.ID,newHash); err != nil{t.Fatalf("сброс пароля: %v",err)}
	changed,hash,err := store.GetCredentials(ctx,"reset-test-user")
	if err != nil{t.Fatalf("получение учетки: %v",err)}
	if hash != newHash{t.Fatalf("хеш: %q, хотя %q",hash,newHash)}
	if changed.TempPasswordUntil == nil{t.Fatal("пароль не стал темповым")}
	if left := time.Until(*changed.TempPasswordUntil); (left-auth.TempPasswordTTL).Abs() > time.Minute{t.Fatalf("срок: %v, хотя %v",left,auth.TempPasswordTTL)}
	if _,err := sessions.FindUser(ctx,accessHash); !errors.Is(err,auth.ErrInvalidToken){t.Fatalf("старый токен: %v, хотя ErrInvalidToken",err)}
	if err := store.ResetPassword(ctx,testActor(admin),strings.ToUpper(admin.ID),newHash); !errors.Is(err,users.ErrSelfReset){t.Fatalf("сам себе: %v, хотя ErrSelfReset",err)}

	for _,id := range []string{"00000000-0000-0000-0000-000000000000","not-a-uuid"}{
		if err := store.ResetPassword(ctx,testActor(admin),id,newHash); !errors.Is(err,users.ErrNotFound){t.Fatalf("%s: %v, хотя ErrNotFound",id,err)}
	}
}

//действия с учетками
//без записи в аудит
func TestUserStoreAudit(t *testing.T){
	ctx,adminPool,appPool := testDB(t)
	admin := newSessionUser(t,ctx,adminPool,appPool,"audit-act-admin")
	store := NewUserStore(appPool)
	actor := testActor(admin)

	user,err := store.CreateTemporary(ctx,actor,"audit-act-user",testPasswordHash,users.RoleUser)
	if err != nil{t.Fatalf("создание: %v",err)}
	t.Cleanup(func(){
		cleanupCtx,cancel := context.WithTimeout(context.Background(),5*time.Second)
		defer cancel()
		if _,err := adminPool.Exec(cleanupCtx,"DELETE FROM public.users WHERE id = $1::uuid",user.ID); err != nil{t.Errorf("удаление юзера: %v",err)}
	})
	if err := store.SetDisabled(ctx,actor,user.ID,true); err != nil{t.Fatalf("отключение: %v",err)}
	if err := store.SetDisabled(ctx,actor,user.ID,true); err != nil{t.Fatalf("повтор: %v",err)}
	if err := store.SetDisabled(ctx,actor,user.ID,false); err != nil{t.Fatalf("включение: %v",err)}
	if err := store.ResetPassword(ctx,actor,user.ID,"$argon2id$reset"); err != nil{t.Fatalf("сброс: %v",err)}
	if err := store.ChangePassword(ctx,actor,testPasswordHash,"$argon2id$own",nil); err != nil{t.Fatalf("смена своего: %v",err)}

	broken := actor
	broken.Addr = netip.Addr{}
	if err := store.SetDisabled(ctx,broken,user.ID,true); err == nil{t.Fatal("отключил без записи в аудит")}
	found,_,err := store.GetCredentials(ctx,"audit-act-user")
	if err != nil{t.Fatalf("получение учетки: %v",err)}
	if found.DisabledAt != nil{t.Fatal("аудит не записался, а учетка отключена")}

	rows,err := adminPool.Query(ctx,"SELECT event || ' ' || target FROM public.audit_log WHERE username = $1 AND addr = $2 AND success ORDER BY id",admin.Username,actor.Addr)
	if err != nil{t.Fatalf("чтение аудита: %v",err)}
	got,err := pgx.CollectRows(rows,pgx.RowTo[string])
	if err != nil{t.Fatalf("чтение аудита: %v",err)}
	want := []string{
		"user_create audit-act-user",
		"user_disable audit-act-user",
		"user_enable audit-act-user",
		"password_reset audit-act-user",
		"password_change audit-act-admin",
	}
	if !slices.Equal(got,want){t.Fatalf("аудит: %q, хотя %q",got,want)}
}