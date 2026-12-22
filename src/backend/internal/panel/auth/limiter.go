package auth

import(
	"sync"
	"time"
	"maps"
)
//======================================
//настройки тормоза входа
const(
	freeAttempts = 5//столько попыток адрес делает без ожидания
	maxWait = 15*time.Minute//дольше этого ждать не заставлю
	forgetAfter = time.Hour//через столько адрес забываю
)
//что помним об одном адресе
type attempts struct{
	count int//скок попыток засчитано
	last time.Time//когда был ласт
	until time.Time//до когда адрес ждет
}
//тормозит подббор пароля по адресу
//счетчик в памяти
type LoginLimiter struct{
	mu sync.Mutex
	addrs map[string]attempts
}
//создаю тормоз
func NewLoginLimiter() *LoginLimiter{return &LoginLimiter{addrs:make(map[string]attempts)}}

//==========================================================
//трай адреса попробовать пароль
//трай засчитываю сразу
//если не считать сразу то пачка такого может проскочить
func (l *LoginLimiter) Try(addr string) time.Duration{
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()

	//тут удаляем то что молчит
	maps.DeleteFunc(l.addrs,func(_ string, a attempts)bool{return now.Sub(a.last)>=forgetAfter})

	a:= l.addrs[addr]
	if wait := a.until.Sub(now); wait>0{return wait}
	a.count++
	a.last = now
	if a.count >= freeAttempts{
		wait := time.Duration(a.count-freeAttempts+1)*time.Minute
		a.until = now.Add(min(wait,maxWait))
	}
	l.addrs[addr] = a
	return 0
}
//пароль проходит
//ретурним попытку и снимает вейт
//прежние фейлы не обнуляем
func (l *LoginLimiter) Success(addr string){
	l.mu.Lock()
	defer l.mu.Unlock()
	a := l.addrs[addr]
	
	if a.count == 0{return}
	a.count--
	a.until = time.Time{}
	l.addrs[addr] = a
}

