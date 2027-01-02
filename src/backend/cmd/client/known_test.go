package main

import(
	"bufio"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bearbine/EasyGround/src/backend/internal/client"
)

//гейт подсунул свой ключ
//клиент должен заметить
func TestCheckPanel(t *testing.T){
	t.Setenv("XDG_CONFIG_HOME",t.TempDir())
	key := "наш ключ"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		if err := json.NewEncoder(w).Encode(map[string][]byte{"key":[]byte(key)}); err != nil{t.Errorf("ответ: %v",err)}
	}))
	defer server.Close()
	addr := server.Listener.Addr().String()
	panel,err := client.New(addr)
	if err != nil{t.Fatalf("клиент: %v",err)}
	check := func(answer string) error{return checkPanel(t.Context(),panel,bufio.NewScanner(strings.NewReader(answer)),addr)}

	if err := check("нет"); err == nil{t.Fatal("отпечаток не совпал, а панели поверил")}
	if err := check("да"); err != nil{t.Fatalf("первый раз: %v",err)}
	if err := check(""); err != nil{t.Fatalf("панель та же, а клиент ее забыл: %v",err)}
	key = "ключ гейта"
	if err := check("да"); err == nil{t.Fatal("ключ подменили, а клиент промолчал")}
}
