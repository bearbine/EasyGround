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
	TempPasswordTTL = 3*24*time.Hour//темппароль
)

var ErrInvalidToken = errors.New("недействительный токен")//одна ошибка на все отказы
var ErrTokenReused = errors.New("токен уже использован") //длинный токен пришел второй раз
