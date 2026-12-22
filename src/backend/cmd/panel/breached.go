package main

import(
	"context"
	"errors"
	"fmt"
	"io"
)

//пароль найден в учетках ОТКАЗАНО
var errBreachedPassword = errors.New("пароль есть в утечках, нужен другой")

type breachChecker interface{
	IsBreached(ctx context.Context, password string)(bool,error)
}
//====================================
//утекший пароль ОТКАЗ
//если молчит то ВАРНИНГ и ПРОПУСК
func checkBreached(ctx context.Context, checker breachChecker, password string, warn io.Writer) error{
	breached,err := checker.IsBreached(ctx,password)
	if err != nil{
		//саму ошибку не выводим
		//там адрес и хеш
		fmt.Fprintln(warn,"WARN: нет ответа от базы, пароль по утечкам не проверен")
		return nil
	}
	if breached{return errBreachedPassword}
	return nil
}