package users

import(
	"strings"
)

//===========================
//проверяем имя для входа и приводим к нижнему регистру
//('a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' || c == '_' || c == '-')
func NormalizeUsername(username string)(string,error){
	if len(username)< 3 || len(username) > 32{return"",ErrInvalidUsername}
	//проверяем каждый байт ДО приведения регистра
	for i := 0; i < len(username); i++{
		c := username[i]
		if !('a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' || c == '_' || c == '-'){return "",ErrInvalidUsername}
	}
	return strings.ToLower(username),nil
}