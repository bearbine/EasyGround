package postgres

import (
	"context"
	"net/netip"
	"testing"
	"time"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/users"
)

//====================
//доабвляем туда входы под прикладной ролью
//имя попадает ток если реально есть
func TestAuditStoreAddLogin(t *testing.T){
	ctx,cancel := context.WithTimeout(context.Background(),10*time.Second)
	defer cancel()

	//админ для чтения и очистки тестовых данных
	adminPool := openTestDB(t,ctx,"TEST_DATABASE_URL","easyground_admin")
	//прикладная роль для теста хранилища
	appPool := openTestDB(t,ctx,"TEST_APP_DATABASE_URL","easyground_app")

	user,err := NewUserStore(appPool).Create(ctx,"audit-test-user",testPasswordHash,users.RoleUser)
	if err != nil{t.Fatalf("создание юзера: %v",err)}
	//удаляем учетку и записи журнала, созданные в тесте
	defer func(){
		cleanupCtx,cleanupCancel := context.WithTimeout(context.Background(),5*time.Second)
		defer cleanupCancel()
		if _,err := adminPool.Exec(cleanupCtx,"DELETE FROM public.audit_log WHERE addr << '192.0.2.0/24'"); err != nil{t.Errorf("удаление записей журнала: %v",err)}
		if _,err := adminPool.Exec(cleanupCtx,"DELETE FROM public.users WHERE id = $1::uuid",user.ID); err != nil{t.Errorf("удаление тестового юзера: %v",err)}
	}()

	store := NewAuditStore(appPool)
	cases := []struct{
		name string
		addr string
		input string
		success bool
		want string
	}{
		//верный вход, имя приводим к нижнему регистру
		{"success","192.0.2.1","Audit-Test-User",true,"audit-test-user"},
		//неверный пароль к существующей учетке: имя пишем
		{"wrong_password","192.0.2.2","audit-test-user",false,"audit-test-user"},
		//в поле имени ввели пароль: в журнале его быть не должно
		{"password_as_name","192.0.2.3","my-secret-password",false,""},
		//такое имя вообще не проходит по правилам
		{"invalid_name","192.0.2.4","мой пароль",false,""},
	}
	for _,tc := range cases{
		t.Run(tc.name,func(t *testing.T){
			if err := store.AddLogin(ctx,tc.input,netip.MustParseAddr(tc.addr),tc.success); err != nil{t.Fatalf("запись входа: %v",err)}

			var event,username string
			var success bool

			//вместо null читаем пустую строку
			err := adminPool.QueryRow(ctx,`
				SELECT event, success, COALESCE(username, '')
				FROM public.audit_log
				WHERE addr = $1::inet
			`,tc.addr).Scan(&event,&success,&username)
			if err != nil{t.Fatalf("чтение записи: %v",err)}
			if event != "login" || success != tc.success || username != tc.want{t.Fatalf("получил %q %v %q, хотя login %v %q",event,success,username,tc.success,tc.want)}
		})
	}
}

//повтор длинного токена
//в журнале будет видно, кого откуда
func TestAuditStoreAddTokenReuse(t *testing.T){
	ctx,cancel := context.WithTimeout(context.Background(),10*time.Second)
	defer cancel()

	//админ для чтения и очистки тестовых данных
	adminPool := openTestDB(t,ctx,"TEST_DATABASE_URL","easyground_admin")
	//прикладная роль для теста хранилища
	appPool := openTestDB(t,ctx,"TEST_APP_DATABASE_URL","easyground_app")

	addr := netip.MustParseAddr("198.51.100.1")
	t.Cleanup(func(){
		cleanupCtx,cleanupCancel := context.WithTimeout(context.Background(),5*time.Second)
		defer cleanupCancel()
		if _,err := adminPool.Exec(cleanupCtx,"DELETE FROM public.audit_log WHERE addr = $1",addr); err != nil{t.Errorf("удаление записей: %v",err)}
	})
	if err := NewAuditStore(appPool).AddTokenReuse(ctx,"audit-reuse",addr); err != nil{t.Fatalf("запись повтора: %v",err)}

	var event,username string
	var success bool
	
	err := adminPool.QueryRow(ctx,"SELECT event, success, username FROM public.audit_log WHERE addr = $1",addr).Scan(&event,&success,&username)
	if err != nil{t.Fatalf("чтение записи: %v",err)}
	if event != "token_reuse" || success || username != "audit-reuse"{t.Fatalf("получил %q %v %q, хотя token_reuse false audit-reuse",event,success,username)}
}