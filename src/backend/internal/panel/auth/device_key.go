package auth

import(
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"encoding/base64"
	"errors"
)

var ErrInvalidProof = errors.New("недействительная подпись запроса")

//открытый ключ устройства
type deviceKey struct{
	Kty string `json:"kty"` //EC
	Crv string `json:"crv"` //P-256
	X string `json:"x"`
	Y string `json:"y"`
	D string `json:"d"` //секрет, пока что тут
}

//base64 без =
var proofEncoding = base64.RawURLEncoding.Strict()

//===================================

//проверка ключа и ретурн его вместе с плевком
func (k deviceKey) parse()(*ecdsa.PublicKey,[]byte,error){
	x,errX := proofEncoding.DecodeString(k.X)
	y,errY := proofEncoding.DecodeString(k.Y)
	if k.Kty != "EC" || k.Crv != "P-256" || k.D != "" || errX != nil || errY != nil || len(x) != 32 || len(y) != 32 {return nil,nil,ErrInvalidProof}

	point := append(append([]byte{4},x...),y...)
	key,err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(),point)
	if err != nil{return nil,nil,ErrInvalidProof}

	//порядок взял от 7638, так рекомендовали мне, если есть лучшее решение то жду предложений
	hash := sha256.Sum256([]byte(`{"crv":"P-256","kty":"EC","x":"`+k.X+`","y":"`+k.Y+`"}`))

	return key,hash[:],nil
}

//фоотпринт слюны
func DeviceHash(key *ecdsa.PublicKey)([]byte,error){
	//4,32x,32y
	point,err := key.Bytes()
	if err != nil || len(point) != 65{return nil,errors.New("нужен ключ P-256")}
	x,y := proofEncoding.EncodeToString(point[1:33]),proofEncoding.EncodeToString(point[33:])
	_,hash,err := deviceKey{Kty:"EC",Crv:"P-256",X:x,Y:y}.parse()

	return hash,err
}