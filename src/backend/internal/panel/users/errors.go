package users

import(
	"errors"
)

var ErrInvalidUsername = errors.New("некоректное имя пользователя")//имя для входа не пройшло проверку
var ErrInvalidRole = errors.New("некоректная роль юзера")//роль не админ и не юзер
var ErrUsernameTaken = errors.New("имя юзера занято") // имя занято
var ErrNotFound = errors.New("юзер не найден")// юзер с таким не найден
var ErrSelfDisable = errors.New("себя отключить нельзя")//иначе можно остаться без админ
var ErrActorDisabled = errors.New("ваша учетка отключена")//админа отключили пока шел запрос
var ErrSelfReset = errors.New("свой пароль меняйте через смену пароля")//просят текущий