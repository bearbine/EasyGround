package protocol

import(
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
)

//номер звонка
//придумает раннер
const CallHeader = "Easyground-Call"

var ErrForged = errors.New("подпись панели не сошлась")

//============================================

//что подписывает кипер
//ток этому пк и ток в этот звонок
func TextToSign(host,call string, text []byte) []byte{return append([]byte("command "+host+" "+call+" "),text...)}

//подпись и сообщение однострочная
func AddSign(sign,text []byte) []byte{return append([]byte(base64.RawStdEncoding.EncodeToString(sign)+" "),text...)}

//сверяю подпись
func CheckSign(key ed25519.PublicKey,host,call string,row []byte)([]byte,error){
	sign,text,_ := bytes.Cut(row,[]byte(" "))
	raw,err := base64.RawStdEncoding.DecodeString(string(sign))
	if err != nil || !ed25519.Verify(key,TextToSign(host,call,text),raw){return nil,ErrForged}

	return text,nil
}