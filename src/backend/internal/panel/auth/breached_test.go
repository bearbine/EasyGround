package auth

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

)

//=======================
//хеш делим на 5 символов для HIBP
func TestBreachRange(t *testing.T){
	//SHA-1 я возьму базу та что написана в документации хибпа
	//("password") = 5BAA61E4C9B93F3F0682250B6CF8331B7EE68FD8
	prefix,suffix := breachRange("password")
	if prefix != "5BAA6"{t.Fatalf("начало хеша: %q, хотя 5BAA6",prefix)}
	if suffix != "1E4C9B93F3F0682250B6CF8331B7EE68FD8"{t.Fatalf("остаток хеша: %q",suffix)}
}

//запрашиваем фейк хибп(инет не нужен)
func TestBreachCheckerIsBreached(t *testing.T){
	const suffix = "1E4C9B93F3F0682250B6CF8331B7EE68FD8"//остаток от нашего
	const other = "0018A45C4D1DEF81644B54AB7F969B88D65" //чужое

	cases := []struct{
		name string
		status int // kod otveta
		body string // otvet
		want bool
		wantErr bool
	}{
		//наш хеш есть в ответе
		{"breached",http.StatusOK,other+":1\r\n"+suffix+":42\r\n",true,false},
		//в ответе только чужие хеши
		{"clean",http.StatusOK,other+":1\r\n",false,false},
		//счетчик 0 это заполнитель HIBP, а не утечка
		{"padding",http.StatusOK,suffix+":0\r\n",false,false},
		//сервис сломан: обязаны вернуть ошибку, а не "пароль чистый"
		{"unavailable",http.StatusServiceUnavailable,"",false,true},
	}

	for _,tc := range cases{
		t.Run(tc.name, func(t *testing.T){
			var path,padding string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request){
				path,padding = r.URL.Path, r.Header.Get("Add-Padding")
				w.WriteHeader(tc.status)
				fmt.Fprint(w,tc.body)
			}))
			defer server.Close()

			checker := &BreachChecker{client:server.Client(), baseURL:server.URL}
			got,err := checker.IsBreached(context.Background(),"password")
			if (err != nil) != tc.wantErr{t.Fatalf("ошибка: %v, хотя ждали ошибку: %v",err,tc.wantErr)}
			if got != tc.want{t.Fatalf("утек: %v, хотя %v",got,tc.want)}
			if path != "/range/5BAA6"{t.Fatalf("путь запроса: %q, хотя /range/5BAA6",path)}
			if padding != "true"{t.Fatalf("Add-Padding: %q, хотя true",padding)}
		})
	}
}