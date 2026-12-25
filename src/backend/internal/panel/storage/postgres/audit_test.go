package postgres

import (
	"context"
	"net/netip"
	"testing"
	"time"
	"errors"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/users"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/audit"
)

//====================
//доабвляем туда входы под прикладной ролью
//имя попадает ток если реально есть
func TestAuditStoreAddLogin(t *testing.T){
	ctx,adminPool,appPool := testDB(t)

	user,err := NewUserStore(appPool).Create(ctx,"audit-test-user",testPasswordHash,users.RoleUser)
	if err != nil{t.Fatalf("создание юзера: %v",err)}
	//удаляем учетку и записи аудита, созданные в тесте
	defer func(){
		cleanupCtx,cleanupCancel := context.WithTimeout(context.Background(),5*time.Second)
		defer cleanupCancel()
		if _,err := adminPool.Exec(cleanupCtx,"DELETE FROM public.audit_log WHERE addr << '192.0.2.0/24'"); err != nil{t.Errorf("удаление записей аудита: %v",err)}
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
		//в поле имени ввели пароль: в аудите его быть не должно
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
//в аудите будет видно, кого откуда
func TestAuditStoreAddTokenReuse(t *testing.T){
	ctx,adminPool,appPool := testDB(t)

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

func TestAuditStoreCheck(t *testing.T){
	ctx,adminPool,appPool := testDB(t)
	store := NewAuditStore(appPool)
	addr := netip.MustParseAddr("198.51.100.2")
	clean := func(){
		cleanupCtx,cancel := context.WithTimeout(context.Background(),5*time.Second)
		defer cancel()
		if _,err := adminPool.Exec(cleanupCtx,"DELETE FROM public.audit_log WHERE addr = $1",addr); err != nil{t.Errorf("очистка: %v",err)}
	}

	tests := []struct{
		name string
		query string
		fromStart bool 
	}{
		{"changed","UPDATE public.audit_log SET username = 'other' WHERE id = $1",true},
		{"deleted","DELETE FROM public.audit_log WHERE id = $1",true},
		//вставил свою запись, хеш взял у настоящей
		{"inserted","INSERT INTO public.audit_log (event, success, addr, mac) SELECT event, success, addr, mac FROM public.audit_log WHERE id = $1",true},
		//отрезал конец: остальное сходится, поэтому нужно помнить последнее место
		{"tail","DELETE FROM public.audit_log WHERE id > $1",false},
	}
	for _,tt := range tests{
		t.Run(tt.name,func(t *testing.T){
			defer clean()
			for range 3{
				if err := store.AddTokenReuse(ctx,"audit-check",addr); err != nil{t.Fatalf("запись: %v",err)}
			}

			last,err := store.Check(ctx,audit.Point{})
			if err != nil{t.Fatalf("целый аудит: %v",err)}
			if _,err := adminPool.Exec(ctx,tt.query,last.ID-1); err != nil{t.Fatalf("подделка: %v",err)}
			if _,err := store.Check(ctx,audit.Point{}); errors.Is(err,audit.ErrBroken) != tt.fromStart{t.Fatalf("с начала: %v",err)}
			if tt.fromStart{return}
			if _,err := store.Check(ctx,last); !errors.Is(err,audit.ErrBroken){t.Fatalf("с последнего места: %v, хотя ErrBroken",err)}
		})
	}
}