package auth

import(
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

//строка хеша испорчена или параметры вне границ
var ErrInvalidHash = errors.New("некоректный хеш пароля")

//параметры argon2id, я взял под основу RFC9106, если не подойдет
//или кто то будет нуждатся в изменении, то меняйтя(ток на рекомендуемый)
const (
	argonTime 	= 3 // проходов по памяти
	argonMemory = 64*1024//память в КиБ, 64МиБ беру а ианче на тестах крашит мой сервер
	argonThreads= 4//потоки
	saltLen     = 16// байт соли
	keyLen 		= 32 //байт хеша

	maxTime		= 10
	maxMemory 	= 256*1024
)

//==================================
//хешируем пароль Argon2id со случайной солью
//$argon2id$v=19$m=65536,t=3,p=4$соль$хеш
func HashPassword(password string)(string,error){
	salt := make([]byte,saltLen)
	if _,err := rand.Read(salt); err != nil{return "",err}

	key := argon2.IDKey([]byte(password),salt,argonTime,argonMemory,argonThreads,keyLen)
	b64 := base64.RawStdEncoding

	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",argon2.Version,argonMemory,argonTime,argonThreads,b64.EncodeToString(salt),b64.EncodeToString(key)),nil
}

//проверяем пароль по строке хеша
// инвалид даст false,nil
// испорченная даст false,ErrInvalidHash
func VerifyPassword(password,encoded string)(bool,error){
	//ровно щесть частей:
	//пусто, алгоритм, версия, пары, соль,хеш
	parts := strings.Split(encoded,"$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id"{return false,ErrInvalidHash}
	if parts[2] != fmt.Sprintf("v=%d",argon2.Version){return false,ErrInvalidHash}

	//разбор паров в нужные типы без преобразования
	var memory,time uint32
	var threads uint8
	if _,err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory,&time,&threads); err != nil{return false,ErrInvalidHash}
	
	//обратная сборка отсекает мусор в конце
	if parts[3] != fmt.Sprintf("m=%d,t=%d,p=%d",memory,time,threads){return false,ErrInvalidHash}
	//аргон уходит в панику при т=0 и п=0, + дохуя памяти уронит серв
	if time < 1 || time > maxTime || threads < 1 || memory < 8*uint32(threads) || memory > maxMemory{return false,ErrInvalidHash}

	b64 := base64.RawStdEncoding
	salt,err := b64.DecodeString(parts[4])
	if err != nil || len(salt) != saltLen{return false,ErrInvalidHash}
	want,err := b64.DecodeString(parts[5])
	if err != nil || len(want) != keyLen{return false,ErrInvalidHash}

	got := argon2.IDKey([]byte(password),salt,time,memory,threads,keyLen)
	
	//важно. тут сраниваю за постоянное время
	//кому интересно почему, то я прошиваю 360, и таким образом я попадаю внутрь на аппаратном уровне
	//тут закрыл это(параноидально я знаю, но за то я спокоен
	//по времени ответа можно подбирать хеш по байтам
	return subtle.ConstantTimeCompare(got,want) == 1,nil
}