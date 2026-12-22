package auth

import(
	"context"
	"errors"
	"fmt"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/users"

)

//одна ошибка на все отказы
var ErrInvalidLogin = errors.New("неверное имя или пароль")
//откуда берем учетку и хеш: на практике это UserStore, в тестах фейк
type credentialStore interface{GetCredentials(ctx context.Context, username string)(users.User,string,error)}
//проверка имени и пароля при входе
type LoginChecker struct{
	store credentialStore//креды
	dummyHash string//запасной хеш
}
//===============================
//создаю проверку и считаю запасной хеш
func NewLoginChecker(store credentialStore)(*LoginChecker,error){
	dummyHash,err := HashPassword("")
	if err != nil{return nil,fmt.Errorf("запасной хеш: %w",err)}
	return &LoginChecker{store:store,dummyHash:dummyHash},nil
}
//пускать или не пускать
//наружу не показываю сбой базы и испорч хеш, только для лога
func (c *LoginChecker) Check(ctx context.Context,username string, password string)(users.User,error){
	user,hash,err := c.store.GetCredentials(ctx,username)
	unknown := errors.Is(err,users.ErrNotFound) || errors.Is(err,users.ErrInvalidUsername)
	if err != nil && !unknown{return users.User{},fmt.Errorf("поиск учетки: %w",err)}
	if unknown{hash = c.dummyHash}//чекаем пароль, чтобьы время ответа не выдало что имени нету

	ok,err := VerifyPassword(password,hash)
	if err != nil{return users.User{},fmt.Errorf("проверка пароля: %w",err)}
	if !ok || unknown || user.DisabledAt != nil{return users.User{},ErrInvalidLogin}
	//отказ толькоо после проверки пароля, иначе отказ был бы быстрее
	
	return user,nil
}

