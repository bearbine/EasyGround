package postgres

import(
	"os"
	"testing"
	"context"
	"time"
	"net/netip"
	"bytes"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/audit"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/auth"
)

//кто делает действия с хостами в тестах
var hostActor = audit.Actor{Username:"test-host-admin",Addr:netip.MustParseAddr("192.0.2.60")}

//отпечаток девайса для сессий
var testKeyHash = auth.HashToken("test-device")

//ключ аудита 
var testAuditKey = []byte("kakzejazajebalsa-pisat-etot-kod-suka-nowyj-god-a-ja-puszy-kod")

//подписывает без памяти
//тесты чистят за собой аудит
type testSigner struct{key []byte}
func (s testSigner) Sign(_ context.Context,record audit.Record,prev []byte)([]byte,error){return record.MAC(s.key,prev),nil}
func (s testSigner) Check(_ context.Context,record audit.Record,prev,mac []byte)(bool,error){return bytes.Equal(mac,record.MAC(s.key,prev)),nil}

//=====================================
// получаем строку подключение к тестдб 
//envName говорит че за роль у нас, если нету то скип
func testDatabaseURL(t *testing.T, envName string)string{
	t.Helper()

	databaseURL := os.Getenv(envName)
	if databaseURL == ""{
		//в CI или частисной настройке может быть ошибка отсутствия DSN
		if  os.Getenv("CI")=="true" ||
			os.Getenv("TEST_DATABASE_URL") != "" ||
			os.Getenv("TEST_APP_DATABASE_URL") != ""{
				t.Fatalf("нету %s", envName)
		}
		t.Skipf("нету %s", envName)
	}
	return databaseURL
}

//юзаем опен а потом скипап для закрытия пула после теста
func openTestDB(t*testing.T, ctx context.Context, envName, wantUser string)*pgxpool.Pool{
	t.Helper()

	pool,err := Open(ctx, testDatabaseURL(t, envName),testSigner{testAuditKey})
	if err != nil{t.Fatalf("подключение к тестовой: %v", err)}
	t.Cleanup(pool.Close)

	//проверяем что работаем именно с тестовой базой
	//я знаю что параноидально, но бывало что я проебывался на этом моменте и подключался к основной
	var databaseName string
	if err:= pool.QueryRow(ctx, "SELECT current_database()").Scan(&databaseName); err != nil {t.Fatalf("проверка имени базы: %v", err)}
	if databaseName != "easyground_test"{t.Fatalf("для теста нужна easyground_test, а не %s", databaseName)}

	//проверяем роль под которой идут запросы
	//и с кем было установление соединение
	var currentUser, sessionUser string
	if err := pool.QueryRow(ctx, "SELECT current_user,session_user").Scan(&currentUser, &sessionUser); err != nil {t.Fatalf("проверка роли базы: %v",err)}
	if currentUser != wantUser||sessionUser != wantUser{t.Fatalf("хотя %q, получили current_user=%q, session_user=%q", wantUser, currentUser, sessionUser)}

	return pool
}

//общее начало теста базы
func testDB(t *testing.T)(context.Context, *pgxpool.Pool,*pgxpool.Pool){
	t.Helper()
	ctx,cancel := context.WithTimeout(context.Background(),10*time.Second)
	t.Cleanup(cancel)

	adminPool := openTestDB(t,ctx,"TEST_DATABASE_URL","easyground_admin")
	appPool := openTestDB(t,ctx,"TEST_APP_DATABASE_URL","easyground_app")

	t.Cleanup(func(){
		cleanupCtx,cancel := context.WithTimeout(context.Background(),5*time.Second)
		defer cancel()
		if _,err := adminPool.Exec(cleanupCtx,"DELETE FROM public.audit_log WHERE username = $1",hostActor.Username); err != nil{t.Errorf("очистка аудита: %v",err)}
	})
	return ctx,adminPool,appPool
}