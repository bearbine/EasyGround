package keeper

import (
	"bytes"
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/hpke"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"sync"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/audit"
)

var ErrNotNext = errors.New("это не продолжение аудита")

//Две последние подписи
//ластовую можна заменить
type lastTwo struct{
	Before []byte `json:"before"` // предпоследняя
	Last []byte `json:"last"`
}
//де факто по хорошему надо запретить перезапись чего либо
//но иногда база может откатить
//тогда в таком случее кеепер будет кричать что аудит тронут

//но это только на словах, потом на тестах я все решу
//если что то поменяю подход

//кипер
type Keeper struct{
	mu sync.Mutex
	key []byte
	path string
	last *lastTwo
	logger *slog.Logger
	password hpke.PrivateKey //открывашка
	command ed25519.PrivateKey //подпись команд
}

//сходится ли старая запись
func (k *Keeper) Check(record audit.Record,prev,mac []byte) bool{return hmac.Equal(mac,record.MAC(k.key,prev))}

//=======================================================

//сохраняю последнюю запись
func (k *Keeper) saveLast(next lastTwo) error{
	text,err := json.Marshal(next)
	if err != nil{return err}
	file,err := os.OpenFile(k.path+".tmp",os.O_WRONLY|os.O_CREATE|os.O_TRUNC,0o600)//#nosec G304
	//НЕ УДАЛЯТЬ А ТО ПОЛОЖИМ CI
	if err != nil{return err}
	_,err = file.Write(text)
	err = errors.Join(err,file.Sync(),file.Close())
	if err == nil{err = os.Rename(k.path+".tmp",k.path)}
	if err != nil{return fmt.Errorf("последние подписи: %w",err)}
	k.last = &next

	return nil
}

//подписываю новую запись
func (k *Keeper) Sign(record audit.Record,prev []byte)([]byte,error){
	
	k.mu.Lock()
	defer k.mu.Unlock()
	
	if k.last != nil && !bytes.Equal(prev,k.last.Last) && !bytes.Equal(prev,k.last.Before){return nil,ErrNotNext}
	if k.last != nil && !bytes.Equal(prev,k.last.Last){k.logger.Warn("последнюю запись заменяют","event",record.Event,"username",record.Username)}
	next := lastTwo{Before:prev,Last:record.MAC(k.key,prev)}
	if err := k.saveLast(next); err != nil{return nil,err}

	return next.Last,nil

}

//читаю ключ и две последние
//ключа нет = новый аудит с нуля
func New(folder string,logger *slog.Logger)(*Keeper,error){
	k := &Keeper{path:filepath.Join(folder,"audit.last"),logger:logger}
	keyPath := filepath.Join(folder,"audit.key")

	var err error
	if k.password,err = loadPasswordKey(folder); err != nil{return nil,err}
	if k.command,err = loadCommandKey(folder); err != nil{return nil,err}
	k.key,err = audit.LoadKey(keyPath)
	if errors.Is(err,fs.ErrNotExist){
		if k.key,err = audit.CreateKey(keyPath); err != nil{return nil,err}
		return k,k.saveLast(lastTwo{})
	}
	if err != nil{return nil,err}

	text,err := os.ReadFile(k.path) //#nosec G304
	if errors.Is(err,fs.ErrNotExist){return k,nil}
	if err != nil{return nil,err}
	if err := json.Unmarshal(text,&k.last); err != nil{return nil,fmt.Errorf("последние подписи повреждены: %w",err)}

	return k,nil
}