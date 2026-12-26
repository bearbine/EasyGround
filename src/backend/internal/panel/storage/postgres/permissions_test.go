package postgres

import(
	"context"
	"errors"
	"testing"
	"time"

    "github.com/jackc/pgx/v5/pgconn"
    "github.com/jackc/pgx/v5/pgxpool"	
)
//======================================
//выполгняем запрос в отдельной транзакции и проверяем код ответа постгре
//пустой код - запрос обязан пройти
//транзакция в откат
func assertSQLState(t *testing.T, ctx context.Context, pool *pgxpool.Pool, query string, code string){
	t.Helper()

	tx,err := pool.Begin(ctx)
	if err != nil{t.Fatalf("открытие транзакции: %v",err)}
	//откат даже если запрос НЕОЖИДАННО ПРОШЕЛ
	defer func(){
		cleanupCtx, cancel := context.WithTimeout(context.Background(),5*time.Second)
		defer cancel()
		if err := tx.Rollback(cleanupCtx); err != nil {t.Errorf("откат транзакции: %v",err)}
	}()

	_,err = tx.Exec(ctx,query)
	//контрольный случай: запрос должен выполнится без оишбки
	if code == ""{
		if err != nil{t.Fatalf("запрос должен пройти, у нас: %v",err)}
		return
	}
	pgErr,ok := errors.AsType[*pgconn.PgError](err)
	if !ok || pgErr.Code != code{t.Fatalf("хотя ошибку %s, у нас %v",code,err)}
}

//проверка что операция денаед прикладной роли
func assertPermissionDenied(t *testing.T, ctx context.Context, pool *pgxpool.Pool,query string){
	t.Helper()
	//42501
	assertSQLState(t,ctx,pool,query,"42501")
}

//проверяем ограничение прав
// каждый запрещенный запрос делается в отдельной транзакции
//42501 то что мы хотим
//ЕСЛИ ЖЕ разрешено получим то роллбеком делаем откат
func TestAppRolePermissions(t *testing.T){
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	appPool := openTestDB(t, ctx, "TEST_APP_DATABASE_URL", "easyground_app")
	//список запрещенных операций
	cases := []struct{
		name string
		query string
	}{
		{
			//запрещаем задавать время создания хоста
			name: "insert_created_at",
            query: `INSERT INTO public.hosts (name, created_at)
                    VALUES ('permission-test-host', now())`,
		},
		{
			//запрещаем задавать ИД хоста
			name: "insert_id",
			query: `INSERT INTO public.hosts (id,name)
					VALUES (gen_random_uuid(), 'permission-test-host')`,
		},
		{
			//запрещаем изменение ИД существующего хоста
			name: "update_id",
			query: `UPDATE public.hosts
					SET id = gen_random_uuid()
					WHERE false`,
		},
		{
			//запрещаем создание таблиц в схеме public
			name:"create_table",
			query: `CREATE TABLE public.easyground_permission_test (id integer)`,
		},
		{
			//запрещаем удаление таблицы хостов
			name: "drop_table",
			query: `DROP TABLE public.hosts`,
		},
		{
			//запрещаем массовую очистку таблицы через TRUNCATE
			name:"truncate_table",
			query:`TRUNCATE TABLE public.hosts`,
		},
		{
			//запрещаем задавать ИД пользователя
			name: "users_insert_id",
			query: `INSERT INTO public.users (id, username, password_hash, role)
					VALUES (gen_random_uuid(), 'perm-test', '$argon2id$x', 'user')`,
		},
		{
			//запрещаем задавать время создания учетки
			name: "users_insert_created_at",
			query: `INSERT INTO public.users (username, password_hash, role, created_at)
					VALUES ('perm-test', '$argon2id$x', 'user', now())`,
		},
		{
			//запрещаем создавать сразу отключенную учетку в обход логики
			name: "users_insert_disabled_at",
			query: `INSERT INTO public.users (username, password_hash, role, disabled_at)
					VALUES ('perm-test', '$argon2id$x', 'user', now())`,
		},
		{
			//запрещаем повышать роль напрямую в базе
			name: "users_update_role",
			query: `UPDATE public.users SET role = 'admin' WHERE false`,
		},
		{
			//запрещаем менять имя: по нему входят и его видно в аудите
			name: "users_update_username",
			query: `UPDATE public.users SET username = 'other' WHERE false`,
		},
		{
			//запрещаем удалять учетки
			name: "users_delete",
			query: `DELETE FROM public.users WHERE false`,
		},
		{
			//запрещаем задавать время записи: иначе запись можно сделать задним числом
			name: "audit_insert_created_at",
			query: `INSERT INTO public.audit_log (event, success, addr, created_at)
					VALUES ('login', false, '192.168.1.50', now())`,
		},
		{
			//запрещаем менять записи аудита
			name: "audit_update",
			query: `UPDATE public.audit_log SET success = true WHERE false`,
		},
		{
			//запрещаем удалять записи аудита
			name: "audit_delete",
			query: `DELETE FROM public.audit_log WHERE false`,
		},
		{
			//запрещаем очищать аудит целиком
			name: "audit_truncate",
			query: `TRUNCATE TABLE public.audit_log`,
		},
		{
			//запрещаем задавать время входа: сессию можно было бы сделать задним числом
			name: "sessions_insert_created_at",
			query: `INSERT INTO public.sessions (user_id, expires_at, created_at)
					VALUES (gen_random_uuid(), now(), now())`,
		},
		{
			//запрещаем отдать сессию другому пользователю
			name: "sessions_update_user_id",
			query: `UPDATE public.sessions SET user_id = gen_random_uuid() WHERE false`,
		},
		{
			//запрещаем продлевать общий срок сессии
			name: "sessions_update_expires_at",
			query: `UPDATE public.sessions SET expires_at = now() WHERE false`,
		},
		{
			//запрещаем привязать сессию к другому девайсу
			name: "sessions_update_key_hash",
			query: `UPDATE public.sessions SET key_hash = '' WHERE false`,
		},
		{
			//запрещаем подменять хеш токена
			name: "tokens_update_hash",
			query: `UPDATE public.session_tokens SET hash = '' WHERE false`,
		},
		{
			//запрещаем продлевать срок токена
			name: "tokens_update_expires_at",
			query: `UPDATE public.session_tokens SET expires_at = now() WHERE false`,
		},
		{
			//запрещаем удалять токены: без старых не заметить повтор
			name: "tokens_delete",
			query: `DELETE FROM public.session_tokens WHERE false`,
		},
	}

	for _, tc := range cases{
		t.Run(tc.name, func(t *testing.T){assertPermissionDenied(t,ctx,appPool,tc.query)})
	}
}