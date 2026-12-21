package auth

import(
	"errors"
	"unicode/utf8"
)

//пароль не подходит по длине или битый
//текст ошибки увидит админ в терминале
var ErrInvalidPassword = errors.New("пароль должен быть от 15 до 128")
const(
	minPasswordLen = 15
	maxPasswordLen = 128
)
//===============================================
//проверяем пароль перед хешированием
func ValidatePassword(password string) error{
	//битую строку нельзя честно посчитать
	if !utf8.ValidString(password){return ErrInvalidPassword}
	n := utf8.RuneCountInString(password)
	if n < minPasswordLen || n > maxPasswordLen{return ErrInvalidPassword}
	
	return nil
}