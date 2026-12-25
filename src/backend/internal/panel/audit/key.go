package audit

import(
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

//32 = 256 = SHA-256
const keySize = 32

var ErrKeyExposed = errors.New("файл ключа аудита могут прочитать другие, нажны права 0600")
var ErrKeyBroken = errors.New("ключ аудита поврежден")

//=============================

//читает ключ аудита из файла
//файла нет = fs.ErrNotExist, создавать ли новый решает уже панель
func LoadKey(path string)([]byte,error){
	file,err := os.Open(path) //#nosec G304
	//путь из настроек панели
	if err != nil{return nil,fmt.Errorf("открытие ключа аудита: %w",err)}
	defer file.Close()

	//права смотрим у уже открытого файла
	//подменить его между ними нельзя(проверка а чтение)
	info,err := file.Stat()
	if err != nil{return nil,fmt.Errorf("права ключа аудита: %w",err)}
	if info.Mode().Perm()&0o077 != 0{return nil,ErrKeyExposed}

	text,err := io.ReadAll(io.LimitReader(file,1024))
	if err != nil{return nil,fmt.Errorf("чтение ключа аудита: %w",err)}
	key,err := hex.DecodeString(strings.TrimSpace(string(text)))
	if err != nil || len(key) != keySize{return nil,ErrKeyBroken}

	return key,nil
}

//создаю новый ключ
func CreateKey(path string)([]byte,error){
	//0_EXCL - ФАЙЛ УЖЕ ЕСТЬ = ОИШБКА
	file,err := os.OpenFile(path,os.O_WRONLY|os.O_CREATE|os.O_EXCL,0o600)//#nosec G304 
	//НЕ УДАЛЯТЬ ИНАЧЕ ПОЛОЖИТЕ НАХУЙ CI (ВЫШЕ ТОЖЕ ОДИН ТАКОЙ)
	if err != nil{return nil,fmt.Errorf("создание ключа аудита: %w",err)}

	key := make([]byte,keySize)
	_,_ = rand.Read(key)//сис генератор, ошбиок не ретурнит
	_,err = file.WriteString(hex.EncodeToString(key)+"\n")
	err = errors.Join(err,file.Sync(),file.Close())
	if err != nil{return nil,errors.Join(fmt.Errorf("запись ключа аудита: %w",err),os.Remove(path))}

	return key,nil
}
