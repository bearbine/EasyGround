package httptransport

import(
	"net/http"
	"net/http/httptest"
	"testing"
)

//какой заголовок принимаем, а какой нет
func TestBearerToken(t *testing.T){
	tests := []struct{
		name string
		header string
		token string
		ok bool
	}{
		//обычный запрос
		{"valid","Bearer abc","abc",true},
		//по стандарту регистр слова Bearer не важен
		{"lowercase","bearer abc","abc",true},
		//заголовка нет
		{"missing","","",false},
		//слово есть, токена нет
		{"no_token","Bearer","",false},
		{"empty_token","Bearer ","",false},
		//токен без слова Bearer
		{"no_scheme","abc","",false},
		//другой способ входа
		{"basic","Basic abc","",false},
	}
	for _,tt := range tests{
		t.Run(tt.name,func(t*testing.T){
			r := httptest.NewRequest(http.MethodGet,"/",nil)
			r.Header.Set("Authorization",tt.header)
			token,ok := bearerToken(r)
			if token != tt.token || ok != tt.ok{t.Fatalf("получили %q %t, хотя %q, %t",token,ok,tt.token,tt.ok)}
		})
	}
}