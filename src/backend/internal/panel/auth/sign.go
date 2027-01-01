package auth

import(
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	json "encoding/json/v2"
	"errors"
	"time"	
)

//подписывает слюну ключом девайса
func SignProof(key *ecdsa.PrivateKey,request SignedRequest,now time.Time)(string,error){
	//4,32х 32y
	point,errPoint := key.PublicKey.Bytes()
	if errPoint != nil || len(point) != 65{return "",errors.New("нужен ключ P-256")}

	header,errHeader := json.Marshal(map[string]any{
		"typ":"dpop+jwt",
		"alg":"ES256",
		"jwk":map[string]string{"kty":"EC","crv":"P-256","x":proofEncoding.EncodeToString(point[1:33]),"y":proofEncoding.EncodeToString(point[33:])},
	})
	claims := map[string]any{"jti":rand.Text(),"htm":request.Method,"htu":request.URL,"iat":now.Unix(),"body_hash":HashBody(request.Body)}
	if request.Token != ""{claims["ath"] = proofEncoding.EncodeToString(HashToken(request.Token))}
	body,errBody := json.Marshal(claims)
	if err := errors.Join(errHeader,errBody); err != nil{return "",err}

	text := proofEncoding.EncodeToString(header)+"."+proofEncoding.EncodeToString(body)
	hash := sha256.Sum256([]byte(text))
	r,s,err := ecdsa.Sign(rand.Reader,key,hash[:])
	if err != nil{return "",err}
	signature := append(r.FillBytes(make([]byte,32)),s.FillBytes(make([]byte,32))...)

	return text+"."+proofEncoding.EncodeToString(signature),nil
}