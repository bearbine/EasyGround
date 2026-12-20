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
//проверка что операция запрещена прикладной роли
func assertPermissionDenied(t *testing.T, ctx context.Context, pool *pgxpool.Pool, query string){
	t.Helper()

	tx, err := pool.Begin(ctx)
	if err != nil{t.Fatalf("открытие транзакции: %v",err)}
	//отказ изменения даже если операция НЕОЖИДАННО разрешена
	defer func(){
		cleanupCtx, cancel := context.WithTimeout(context.Background(),5*time.Second)
		defer cancel()
		//роллбак гарантирует нам откат, даже если разрешено
		if err := tx.Rollback(cleanupCtx);err != nil{t.Errorf("откат транзакции: %v",err)}
	}()

	_,err = tx.Exec(ctx,query)
	
	pgErr,ok := errors.AsType[*pgconn.PgError](err)
	if !ok || pgErr.Code != "42501" { // 42501 отказ в доступе если что
		t.Fatalf("хотя ошибку 42501, у нас: %v",err)
	}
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
	}

	for _, tc := range cases{
		t.Run(tc.name, func(t *testing.T){assertPermissionDenied(t,ctx,appPool,tc.query)})
	}
}