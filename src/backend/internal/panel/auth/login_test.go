package auth

import(
	"context"
	"errors"
	"testing"
	"time"
	"testing/synctest"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/users"
)

//вместо базы тут будет сторедж в учеткой
type fakeCredentials struct{
	user users.User
	hash string
	err error
}

//гетит учетку только по имени(как реальная)
func(f fakeCredentials) GetCredentials(_ context.Context, username string)(users.User,string,error){
	if f.err != nil{return users.User{},"",f.err}
	if username != f.user.Username{return users.User{},"",users.ErrNotFound}
	return f.user,f.hash,nil
}
//=================================
//пускаю учетку с паролем 
func TestLoginCheck(t *testing.T){
	hash,err := HashPassword("passpasspass")
	if err != nil{t.Fatalf("хеш: %v",err)}
	disabledAt := time.Now()
	tomorrow,yesterday := time.Now().Add(24*time.Hour),time.Now().Add(-24*time.Hour)

	tests := []struct{
		name string
		username string
		password string
		disabledAt *time.Time
		tempUntil *time.Time
		err error
	}{
		//верный вход
		{"correct","admin","passpasspass",nil,nil,nil},
		//неверный пароль
		{"wrong_password","admin","wrong-password-1",nil,nil,ErrInvalidLogin},
		//такого имени нет: ответ тот же, что при неверном пароле
		{"unknown_user","nobody","passpasspass",nil,nil,ErrInvalidLogin},
		//учетка отключена: верный пароль не помогает
		{"disabled","admin","passpasspass",&disabledAt,nil,ErrInvalidLogin},
		//пустой пароль подходит к запасному хешу, но имени все равно нет
		{"unknown_empty_password","nobody","",nil,nil,ErrInvalidLogin},
		//темповый пароль еще живет
		{"temporary","admin","passpasspass",nil,&tomorrow,nil},
		//темповый сгорел: пароль верный, но уже не пускает
		{"temporary_expired","admin","passpasspass",nil,&yesterday,ErrInvalidLogin},
	}
	for _,tt := range tests{
		t.Run(tt.name, func(t *testing.T){
			store := fakeCredentials{user:users.User{ID:"1",Username:"admin",DisabledAt:tt.disabledAt,TempPasswordUntil:tt.tempUntil},hash:hash}
			checker,err := NewLoginChecker(store)
			if err != nil{t.Fatalf("создание проверки: %v",err)}
			
			user,_,err := checker.Check(t.Context(),tt.username,tt.password)
			if !errors.Is(err,tt.err){t.Fatalf("ошибка: получил %v, хотя %v",err,tt.err)}
			if tt.err != nil && user != (users.User{}){t.Fatalf("при отказе вернулась учетка %+v",user)}
			if tt.err == nil && user.Username != "admin"{t.Fatalf("имя: %q, хотя admin",user.Username)}
		})
	}
}

//для анкновн имени пароль проверяем
//а запасной хеш спецом портим, что бы в конце концов дать что проверка была
func TestLoginCheckUsesDummyHash(t *testing.T){
	for _,storeErr := range []error{users.ErrNotFound,users.ErrInvalidUsername}{
		checker,err := NewLoginChecker(fakeCredentials{err:storeErr})
		if err != nil{t.Fatalf("создание проверки: %v",err)}
		checker.dummyHash = "broken"
		_,_,err = checker.Check(t.Context(),"nobody","passpasspass")
		if !errors.Is(err,ErrInvalidHash){t.Fatalf("%v: получил %v, хотя %v",storeErr,err,ErrInvalidHash)}
	}
}

//упавшая база это не "неверный пароль"
func TestLoginCheckStoreFailure(t *testing.T){
	storeErr := errors.New("база недоступна")
	checker,err := NewLoginChecker(fakeCredentials{err:storeErr})
	if err != nil{t.Fatalf("создание проверки %v",err)}
	_,_,err = checker.Check(t.Context(),"admin","passpasspass")
	if !errors.Is(err,storeErr){t.Fatalf("ошибка: %v, хотя %v",err,storeErr)}
}

//пароли ппроверяем по 2 сразу, остальные ждут до 5сек
func TestLoginCheckQueue(t *testing.T){
	synctest.Test(t,func(t *testing.T){
		hash,err := HashPassword("passpasspass")
		if err != nil{t.Fatalf("хеш: %v",err)}
		checker,err := NewLoginChecker(fakeCredentials{user:users.User{Username:"admin"},hash:hash})
		if err != nil{t.Fatalf("создание проверки: %v",err)}

		for range 2{checker.slots <- struct{}{}}
		start := time.Now()
		_,_,err = checker.Check(t.Context(),"admin","passpasspass")
		if !errors.Is(err,ErrLoginBusy){t.Fatalf("мест нет: получил %v, хотя %v",err,ErrLoginBusy)}
		if waited := time.Since(start); waited != 5*time.Second{t.Fatalf("ждал %v, ожидал 5с",waited)}

		//через сек одно будет фри и тот кто ждет зайдет
		go func(){
			time.Sleep(time.Second)
			<-checker.slots
		}()
		if _,_,err := checker.Check(t.Context(),"admin","passpasspass"); err != nil{t.Fatalf("место освободилось: %v",err)}
		if len(checker.slots) != 1{t.Fatalf("занято мест: %d, хотя 1",len(checker.slots))}
	})
}