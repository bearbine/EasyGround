package auth

import(
	"crypto/rand"
	"crypto/sha256"
)

//=======================================================

//создаю случайный токен: хеш к базе а токен клиенту
func NewToken()(token string,hash []byte){
	token = rand.Text()
	return token,HashToken(token)
}

//хеш токена для поиска по базе
func HashToken(token string)[]byte{
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}