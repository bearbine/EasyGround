package auth

import(
	"crypto/ecdsa"
	"crypto/sha256"
	json "encoding/json/v2"
	"errors"
	"math/big"
	"strings"
	"time"	
)

//на сколько часы могут расходится
const proofWindow = time.Minute
//обычная записка на 500байт
const maxProofSize = 2048

//запрос, к которому приложен слюна
type SignedRequest struct{
	Method string
	URL string //адрес без параметров после ?
	Token string //короткий токен
	Body []byte //внутренности
}

//что узнали из верной записки
type Proof struct{
	KeyHash []byte //отпечаток ключа устройства
	ID string //ид
	IssuedAt time.Time //подпись
	BodyHash string //хеш содержимого
}

//хеш содержимого
func HashBody(body []byte) string{
	hash := sha256.Sum256(body)
	return proofEncoding.EncodeToString(hash[:])
}

//=======================================================

//проверка слюны по 9449
func CheckProof(text string,request SignedRequest,now time.Time)(Proof,error){
	//слюна это три харчи через - заголовок, содержимое, подпись
	parts := strings.Split(text,".")
	if len(text) > maxProofSize || len(parts) != 3{return Proof{},ErrInvalidProof}

	var header struct{
		Typ string `json:"typ"`
		Alg string `json:"alg"`
		Key deviceKey `json:"jwk"`
	}
	var claims struct{
		ID string `json:"jti"`
		Method string `json:"htm"`
		URL string `json:"htu"`
		IssuedAt int64 `json:"iat"`
		TokenHash string `json:"ath"`
		BodyHash string `json:"body_hash"`
	}
	headerText,errHeader := proofEncoding.DecodeString(parts[0])
	claimsText,errClaims := proofEncoding.DecodeString(parts[1])
	signature,errSignature := proofEncoding.DecodeString(parts[2])
	err := errors.Join(errHeader,errClaims,errSignature,json.Unmarshal(headerText, &header),json.Unmarshal(claimsText, &claims))
	
	//принимаю только мой алгоритм который просит сама слюна
	if err != nil || header.Typ != "dpop+jwt" || header.Alg != "ES256" || len(signature) != 64{return Proof{},ErrInvalidProof}

	//подпись
	key,keyHash,err := header.Key.parse()
	if err != nil{return Proof{},err}
	hash := sha256.Sum256([]byte(parts[0]+"."+parts[1]))
	r,s := new(big.Int).SetBytes(signature[:32]),new(big.Int).SetBytes(signature[32:])
	if !ecdsa.Verify(key,hash[:],r,s){return Proof{},ErrInvalidProof}

	tokenHash := ""
	if request.Token != ""{tokenHash = proofEncoding.EncodeToString(HashToken(request.Token))}
	issuedAt := time.Unix(claims.IssuedAt,0)
	fresh := now.Sub(issuedAt).Abs() <= proofWindow
	if claims.ID == "" || claims.Method != request.Method || claims.URL != request.URL || claims.TokenHash != tokenHash  || !fresh {return Proof{},ErrInvalidProof}

	return Proof{KeyHash:keyHash,ID:claims.ID,IssuedAt: issuedAt,BodyHash:claims.BodyHash},nil
}