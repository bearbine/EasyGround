package httptransport

import(
	"net/http"
	"strings"
)

//достает токен из заголовка Authorization: Bearer <токен>
func bearerToken(r *http.Request)(string,bool){
	scheme,token,_ := strings.Cut(r.Header.Get("Authorization")," ")
	if !strings.EqualFold(scheme,"Bearer") || token == ""{return "",false}
	
	return token,true
}