package audit

import(
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strconv"
	"strings"
)

var ErrCheckpointBroken = errors.New("контрольная точка аудита повреждена")

//==================================================

//читает контрольную точку сторожа
func LoadCheckpoint(path string)(Point,error){
	text,err := os.ReadFile(path) //#nosec G304
	//НЕ УДАЛЯТЬ А ТО УПАДЕТ 
	if errors.Is(err,fs.ErrNotExist){return Point{},nil}
	if err != nil{return Point{},fmt.Errorf("чтение чекпоинта аудита: %w",err)}

	idText,macText,_ := strings.Cut(strings.TrimSpace(string(text))," ")
	id,idErr := strconv.ParseInt(idText,10,64)
	mac,macErr := hex.DecodeString(macText)
	if idErr != nil || macErr != nil || id <= 0 || len(mac) != sha256.Size{return Point{},ErrCheckpointBroken}

	return Point{ID:id,MAC:mac},nil
}

//сохраняет чекпоинт точку
func SaveCheckpoint(path string,point Point) error{
	temp := path+".tmp"
	file,err := os.OpenFile(temp,os.O_WRONLY|os.O_CREATE|os.O_TRUNC,0o600) //#nosec G304
	//НЕ УДАЛЯТЬ
	if err != nil{return fmt.Errorf("запись чекпоинта аудита: %w",err)}
	_,err = fmt.Fprintf(file,"%d %x\n",point.ID,point.MAC)
	err = errors.Join(err,file.Sync(),file.Close())
	if err == nil{err = os.Rename(temp,path)}
	if err != nil{return fmt.Errorf("запись чекпоинта аудита: %w",err)}

	return nil
}