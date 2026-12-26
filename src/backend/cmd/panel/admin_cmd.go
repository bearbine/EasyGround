package main

import(
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/config"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/storage/postgres"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/users"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/auth"
	"github.com/bearbine/EasyGround/src/backend/internal/terminal"
)

//печатаем ошибку для тела и возвращаем код выхода 1
func fail(err error) int{
	fmt.Fprintln(os.Stderr,"ошибка:",err)
	return 1
}
//=========================================
//все что может упасть без пароль, проверяем до ввода
func runCreateAdmin(args []string) int{
	flags := flag.NewFlagSet("create-admin",flag.ContinueOnError)
	username := flags.String("username","","имя администратора")
	//неизвестный флаг: код 2 = неправильный
	if err := flags.Parse(args); err != nil{return 2}
	if _,err := users.NormalizeUsername(*username); err != nil{return fail(err)}

	cfg,err := config.Load()
	if err != nil{return fail(err)}

	breaches := auth.NewBreachChecker()
	check := func(password string) error{return checkBreached(context.Background(),breaches,password,os.Stderr)}
	
	var password string
	for{
		password,err = readNewPassword(terminal.ReadTerminalPassword,check)
		if err == nil{break}
		fail(err)
		badPassword := errors.Is(err,auth.ErrInvalidPassword) || errors.Is(err,errBreachedPassword) || errors.Is(err,errPasswordMismatch)
		if !badPassword{return 1}
	}

	ctx,cancel := context.WithTimeout(context.Background(),30*time.Second)
	defer cancel()

	pool,err := postgres.Open(ctx,cfg.DatabaseURL,nil)
	if err != nil{return fail(err)}
	defer pool.Close()

	user,err := createAdmin(ctx,postgres.NewUserStore(pool),*username,password)
	if err != nil{return fail(err)}

	fmt.Fprintf(os.Stderr,"администратор создан\n имя: %s\n роль: %s\n ID: %s\n дата: %s\n", user.Username, user.Role, user.ID, user.CreatedAt.Local().Format("2006-01-02 15:04:05 MST"))
	return 0
}