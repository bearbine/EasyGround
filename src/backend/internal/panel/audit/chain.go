package audit

import(
	"crypto/hmac"
	"crypto/sha256"
	"fmt"
	"net/netip"
	"strconv"
	"time"
	"errors"
)

//одна запись аудита
type Record struct{
	CreatedAt time.Time //когда
	Event Event //что случилось
	Success bool //удалось или отказ
	Username string //кто, пусто = неизвестное имя
	Addr netip.Addr //откуда
	Target string //над кем или чем, пусто у входов
}

//цепочка не сходится
var ErrBroken = errors.New("аудит подделан")

//место в цепочке
//пустое только в начале
type Point struct{
	ID int64
	MAC []byte
}

//запись вместе с номером
type Entry struct{
	ID int64
	Record
}

//=======================================

//хеш записи, хеша прошлой записи и всех полей
//у первой нету прошлого поэтому prev пустой
func (r Record) MAC(key,prev []byte) []byte{
	mac := hmac.New(sha256.New,key)
	for _,field := range []string{
		string(prev),
		r.CreatedAt.UTC().Format(time.RFC3339Nano),
		string(r.Event),
		strconv.FormatBool(r.Success),
		r.Username,
		r.Addr.String(),
		r.Target,
	}{
		fmt.Fprintf(mac,"%d:%s",len(field),field)
	}
	return mac.Sum(nil)
}