package app 

import(
	"errors"
	"log/slog"
	"testing"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/config"

)

//========================================

//на каких аддр запустится а на каких не
func TestCheckAddr(t *testing.T){
	tests := []struct{
		name string
		addr string
		want error
	}{
		{"ipv4","127.0.0.1:8080",nil},
		{"ipv6","[::1]:8080",nil},
		//все сетевые карты сразу, даже если адрес не указан
		{"all_ipv4","0.0.0.0:8080",errPublicAddr},
		{"all_ipv6","[::]:8080",errPublicAddr},
		{"empty_host",":8080",errPublicAddr},
		//адрес в домашней сети
		{"lan","192.168.1.10:8080",errPublicAddr},
		//куда ведет имя, решает система
		{"name","localhost:8080",errPublicAddr},
		//порт забыли
		{"no_port","127.0.0.1",errPublicAddr},
	}
	for _,tt := range tests{
		t.Run(tt.name,func(t *testing.T){
			if err := checkAddr(tt.addr); !errors.Is(err,tt.want){t.Fatalf("ошибка: %v,хотя %v",err,tt.want)}
		})
	}
}

//панель проверяет адрес раньше всего даж до базы
func TestRunRejectsPublicAddr(t *testing.T){
	for _,addrs := range [][2]string{{"0.0.0.0:8080","127.0.0.1:8081"},{"127.0.0.1:8080","0.0.0.0:8081"}}{
		err := Run(t.Context(),addrs[0],addrs[1],config.Config{},slog.New(slog.DiscardHandler))
		if !errors.Is(err,errPublicAddr){t.Errorf("%v: %v, хотя %v",addrs,err,errPublicAddr)}
	}
}