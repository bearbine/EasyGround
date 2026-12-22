package main

import(
	"errors"
	"fmt"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/auth"
)

//мисматч пароля с первым
var errPasswordMismatch = errors.New("пароли не совпадают")

//==========================================
//спрашиваем новый пароль ДВАЖДЫ
//check проверка по утечкам
func readNewPassword(read func(prompt string)(string,error),check func(password string) error)(string,error){
	password,err := read("пароль: ")
	if err != nil{return "",fmt.Errorf("ввод пароля: %w",err)}
	//слабый пароль отсекаем сразу
	if err := auth.ValidatePassword(password); err != nil{return "",err}
	//утекший отсекаем
	if err := check(password); err != nil{return "",err}

	confirm,err := read("повтори пароль: ")
	if err != nil{return "",fmt.Errorf("повтор пароля: %w",err)}
	if password != confirm{return "", errPasswordMismatch}

	return password,nil
}