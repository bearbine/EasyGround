package users

import(

)

//роль определяет права в панели
type Role string
const (
	RoleAdmin Role = "admin"//управляет всем
	RoleUser Role = "user" //управляет только СВОИМ сервером
)

//=======================
//парсим роль, только точное совпадение
func ParseRole(s string)(Role,error){
	switch Role(s){
	case RoleAdmin,RoleUser:
		return Role(s),nil
	}
	return "",ErrInvalidRole
}