package auth

import(
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/users"

)

//одна ошибка на все отказы
var ErrInvalidLogin = errors.New("неверное имя или пароль")
//все места заняты дольше 5 сек, пароль не проверил
var ErrLoginBusy = errors.New("слишком много входов сразу")
const(
	maxChecks = 2//скок проверяем за раз
	maxQueueWait = 5*time.Second//скок стоим в очереди
)
//откуда берем учетку и хеш: на практике это UserStore, в тестах фейк
type credentialStore interface{GetCredentials(ctx context.Context, username string)(users.User,string,error)}
//проверка имени и пароля при входе
type LoginChecker struct{
	store credentialStore//креды
	dummyHash string//запасной хеш
	slots chan struct{} //места для проверок
}
//===============================
//создаю проверку и считаю запасной хеш
func NewLoginChecker(store credentialStore)(*LoginChecker,error){
	dummyHash,err := HashPassword("")
	if err != nil{return nil,fmt.Errorf("запасной хеш: %w",err)}
	return &LoginChecker{store:store,dummyHash:dummyHash,slots:make(chan struct{},maxChecks)},nil
}
//пускать или не пускать
//наружу не показываю сбой базы и испорч хеш, только для лога
func (c *LoginChecker) Check(ctx context.Context,username string, password string)(users.User,string,error){
	user,hash,err := c.store.GetCredentials(ctx,username)
	unknown := errors.Is(err,users.ErrNotFound) || errors.Is(err,users.ErrInvalidUsername)
	if err != nil && !unknown{return users.User{},"",fmt.Errorf("поиск учетки: %w",err)}
	if unknown{hash = c.dummyHash}//чекаем пароль, чтобьы время ответа не выдало что имени нету
	if err := c.takeSlot(ctx); err != nil{return users.User{},"",err}
	defer func(){<-c.slots}()

	ok,err := VerifyPassword(password,hash)
	if err != nil{return users.User{},"",fmt.Errorf("проверка пароля: %w",err)}
	expired := user.TempPasswordUntil != nil && !time.Now().Before(*user.TempPasswordUntil)
	if !ok || unknown || expired || user.DisabledAt != nil{return users.User{},"",ErrInvalidLogin}
	//отказ толькоо после проверки пароля, иначе отказ был бы быстрее
	
	return user,hash,nil
}
//занимаем место для проверки пароля
//если нету места за 5 сек или клиента нет то дает ErrLoginBusy
func (c *LoginChecker) takeSlot(ctx context.Context) error{
	ctx,cancel := context.WithTimeout(ctx,maxQueueWait)
	defer cancel()
	select{
	case c.slots <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ErrLoginBusy
	}
}

