package auth

import(
	"time"
	"errors"
)

//срок сессии
const(
	AccessTTL = 5*time.Minute //короткий токен
	RefreshTTL = 7*24*time.Hour //длинный токен
	SessionTTL = 30*24*time.Hour//сессия
)

//одна ошибка на все отказы
var ErrInvalidToken = errors.New("недействительный токен")