package users

import(
	"errors"
)

//имя для входа не пройшло проверку
var ErrInvalidUsername = errors.New("некоректное имя пользователя")
//роль не админ и не юзер
var ErrInvalidRole = errors.New("некоректная роль юзера")