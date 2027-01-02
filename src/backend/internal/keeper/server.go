package keeper

import(
	"errors"
	"net/http"
	json "encoding/json/v2"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/audit"
)

const maxRequest = 16<<10

//че просит панель
type request struct{
	Record audit.Record `json:"record"`
	Prev []byte `json:"prev"`
	MAC []byte `json:"mac"`
	Device []byte `json:"device"` //ток для пароля
	Sealed string `json:"sealed"` //ток для пароля
	Host string `json:"host"`// ток для команд
	Call string `json:"call"`// ток для команд
	Text []byte `json:"text"`// ток для команд
}

//запирашка
func (k *Keeper) givePasswordKey(w http.ResponseWriter, _ *http.Request){_,_ = w.Write(k.PasswordKey())}
//===========================================================

//че умеет кипер
func NewHandler(k *Keeper) http.Handler{
	mux := http.NewServeMux()
	mux.HandleFunc("POST /audit/sign",k.signAudit)//подписать новую
	mux.HandleFunc("POST /audit/check",k.checkAudit)//проверить старую
	mux.HandleFunc("POST /password/key",k.givePasswordKey)//запирашка
	mux.HandleFunc("POST /password/open",k.openPassword)//открывашка
	mux.HandleFunc("POST /command/sign",k.signCommand)//подписать команду

	return mux
}

//читаю че просят
func readRequest(w http.ResponseWriter,r *http.Request)(request,bool){
	var asked request
	err := json.UnmarshalRead(http.MaxBytesReader(w,r.Body,maxRequest),&asked,json.RejectUnknownMembers(true))
	if err != nil{http.Error(w,"непонятный запрос",http.StatusBadRequest);return request{},false}

	return asked,true
}

//проверить старую запись
func (k *Keeper) checkAudit(w http.ResponseWriter,r *http.Request){
	asked,ok := readRequest(w,r)
	if !ok{return}
	if !k.Check(asked.Record,asked.Prev,asked.MAC){http.Error(w,"не сходится",http.StatusConflict);return}

	w.WriteHeader(http.StatusNoContent)
}

//подписать новую запись
func (k *Keeper) signAudit(w http.ResponseWriter,r *http.Request){
	asked,ok := readRequest(w,r)
	if !ok{return}
	mac,err := k.Sign(asked.Record,asked.Prev)
	if errors.Is(err,ErrNotNext){
		k.logger.Error("просят переписать аудит","event",asked.Record.Event,"username",asked.Record.Username)
		http.Error(w,err.Error(),http.StatusConflict)
		return
	}
	if err != nil{
		k.logger.Error("аудит не подписан","error",err)
		http.Error(w,"не удалось подписать",http.StatusInternalServerError)
		return
	}
	_,_ = w.Write(mac)
}

//открывашка пасса
func (k *Keeper) openPassword(w http.ResponseWriter, r *http.Request){
	asked,ok := readRequest(w,r)
	if !ok{return}
	password,err := k.OpenPassword(asked.Device,asked.Sealed)
	if err != nil{http.Error(w,err.Error(),http.StatusUnprocessableEntity);return}

	_,_ = w.Write([]byte(password))
}

//подпись команды раннеру
func (k *Keeper) signCommand(w http.ResponseWriter,r *http.Request){
	asked,ok := readRequest(w,r)
	if !ok{return}

	sign,err := k.SignCommand(asked.Host,asked.Call,asked.Text)
	if err != nil{http.Error(w,err.Error(),http.StatusBadRequest); return}

	_,_ = w.Write(sign)
}