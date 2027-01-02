package auth

import(
	"crypto/ecdh"
	"crypto/hpke"
	"crypto/sha256"
	"errors"
	"fmt"
)

//чужой ключ
//чужой девайс
//пароль тронули по дороге
var ErrSealed = errors.New("пароль не расшифровать")

//запора
//RFC 9180
var passwordLock = hpke.DHKEM(ecdh.X25519())

//ключ из 32 случайных байт
func PasswordKey(secret []byte)(hpke.PrivateKey,error){return passwordLock.NewPrivateKey(secret)}
//отпечаток
func Fingerprint(key []byte) string{
	hash := sha256.Sum256(key)

	//удобно режим на куски
	//f72ef00c4fe8d132b09325a2394d93014201a6b43f8395269b5e48bb2b072362(ключ кипера)
	//f72e f00c 4fe8 d132 b093 25a2 то же самое но удобнее для нас
	return fmt.Sprintf("%x %x %x %x %x %x",hash[0:2],hash[2:4],hash[4:6],hash[6:8],hash[8:10],hash[10:12])
}

//онетайм ключ
func OneTimeKey()(hpke.PrivateKey,error){return passwordLock.GenerateKey()}

//=========================================================

//запора пароля открываемая кипером
//device = отпечаток ключа со слюнки
func SealPassword(key,device []byte, password string)(string,error){
	public,err := passwordLock.NewPublicKey(key)
	if err != nil{return "",fmt.Errorf("ключ для паролей: %w",err)}
	sealed,err := hpke.Seal(public,hpke.HKDFSHA256(),hpke.ChaCha20Poly1305(),device,[]byte(password))

	return proofEncoding.EncodeToString(sealed),err
}

//открытие пароля
func OpenPassword(key hpke.PrivateKey, device []byte,sealed string)(string, error){
	text,err := proofEncoding.DecodeString(sealed)
	if err != nil {return "",ErrSealed}
	password,err := hpke.Open(key,hpke.HKDFSHA256(),hpke.ChaCha20Poly1305(),device,text)
	if err != nil{return "",ErrSealed}

	return string(password),nil
}