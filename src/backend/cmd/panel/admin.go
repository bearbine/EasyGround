package main

import(
	"context"
	"fmt"
	
	"github.com/bearbine/EasyGround/src/backend/internal/panel/auth"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/users"
)

type userCreator interface{
	Create(ctx context.Context, username string, passwordHash string, role users.Role)(users.User,error)
}
//=======================================================
//создаем админа
//проверка имени пароля и хеша
func createAdmin(ctx context.Context, store userCreator, username string, password string)(users.User,error){
	username,err := users.NormalizeUsername(username)
	if err != nil{return users.User{},err}
	if err := auth.ValidatePassword(password); err != nil{return users.User{},err}

	hash,err := auth.HashPassword(password)
	if err != nil{return users.User{},fmt.Errorf("хеш пароля: %w",err)}

	return store.Create(ctx,username,hash,users.RoleAdmin)
}