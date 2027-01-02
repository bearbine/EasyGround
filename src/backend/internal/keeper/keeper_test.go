package keeper

import (
	"bytes"
	"crypto/ed25519"
	"errors"
	"log/slog"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/audit"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/auth"
	"github.com/bearbine/EasyGround/src/backend/internal/protocol"
	"github.com/bearbine/EasyGround/src/backend/internal/socket"
)

//прошлое не переписать
//откат базы не ломает
func TestKeeperSign(t *testing.T){
	var logs bytes.Buffer
	folder,logger := t.TempDir(),slog.New(slog.NewTextHandler(&logs,nil))
	k,err := New(folder,logger)
	if err != nil{t.Fatalf("кипер: %v",err)}
	record := func(who string) audit.Record{return audit.Record{CreatedAt:time.Unix(1,0),Event:audit.Login,Username:who,Addr:netip.MustParseAddr("192.0.2.1")}}
	//========
	sign := func(step,who string,prev []byte,want error) []byte{
		t.Helper()
		mac,err := k.Sign(record(who),prev)
		if !errors.Is(err,want){t.Fatalf("%s: %v, хотя %v",step,err,want)}
		return mac
	}
	//=============
	sign("начало не с начала","vova",[]byte("чужая"),ErrNotNext)
	first := sign("первая","vova",nil,nil)
	second := sign("вторая","petya",first,nil)
	if logs.Len() != 0{t.Fatalf("кричит зря: %s",&logs)}
	again := sign("база откатила вторую","roma",first,nil)
	if !strings.Contains(logs.String(),"заменяют"){t.Fatal("последнюю заменили, а кипер молчит")}
	sign("от откаченной","roma",second,ErrNotNext)
	sign("третья","vova",again,nil)
	sign("переписать первую","hacker",nil,ErrNotNext)
	sign("переписать вторую","hacker",first,ErrNotNext)

	//перезапустили
	if k,err = New(folder,logger); err != nil{t.Fatalf("второй запуск: %v",err)}
	sign("после перезапуска","hacker",first,ErrNotNext)
	if !k.Check(record("vova"),nil,first) || k.Check(record("hacker"),nil,first){t.Fatal("проверка старой записи врет")}
}

//через сокет доезд
func TestKeeperSocket(t *testing.T){
	folder,logger := t.TempDir(),slog.New(slog.DiscardHandler)
	k,err := New(folder,logger)
	if err != nil{t.Fatalf("кипер: %v",err)}
	path := filepath.Join(folder,"keeper")
	listener,err := socket.Listen(path,os.Getuid(),logger)
	if err != nil{t.Fatalf("сокет: %v",err)}
	server := &http.Server{Handler:NewHandler(k)}
	go func(){_ = server.Serve(listener)}()
	t.Cleanup(func(){_ = server.Close()})

	client := NewClient(path,os.Getuid())
	record := audit.Record{CreatedAt:time.Now(),Event:audit.FilePut,Success:true,Username:"вова",Addr:netip.MustParseAddr("192.0.2.1"),Target:"мир: a b.jar"}
	mac,err := client.Sign(t.Context(),record,nil)
	if err != nil || !bytes.Equal(mac,record.MAC(k.key,nil)){t.Fatalf("подпись: %x %v",mac,err)}
	if ok,err := client.Check(t.Context(),record,nil,mac); err != nil || !ok{t.Fatalf("верная запись: %v %v",ok,err)}
	record.Target = "другой"
	if ok,err := client.Check(t.Context(),record,nil,mac); err != nil || ok{t.Fatalf("подделка: %v %v",ok,err)}
	if _,err := client.Sign(t.Context(),record,[]byte("чужая")); !errors.Is(err,ErrNotNext){t.Fatalf("прошлое: %v, хотя ErrNotNext",err)}
	key,err := client.PasswordKey(t.Context())
	if err != nil{t.Fatalf("ключ для паролей: %v",err)}
	sealed,err := auth.SealPassword(key,[]byte("девайс"),"мой пароль")
	if err != nil{t.Fatalf("запираю: %v",err)}
	if got,err := client.OpenPassword(t.Context(),[]byte("девайс"),sealed); err != nil || got != "мой пароль"{t.Fatalf("пароль: %q %v",got,err)}
	if _,err := client.OpenPassword(t.Context(),[]byte("вор"),sealed); !errors.Is(err,auth.ErrSealed){t.Fatalf("чужой девайс: %v, хотя ErrSealed",err)}
	stop := []byte(`{"id":"ABCDEFGHIJKLMNOPQRSTUVWXYZ","until":"2027-01-02T10:00:00Z","do":"stop","server":"22222222-2222-4222-8222-222222222222"}`)
	sign,err := client.SignCommand(t.Context(),"пк","звонок",stop)
	if err != nil || !ed25519.Verify(k.CommandKey(),protocol.TextToSign("пк","звонок",stop),sign){t.Fatalf("команда: %x %v",sign,err)}
	if _,err := client.SignCommand(t.Context(),"пк","звонок",[]byte("что угодно")); err == nil{t.Fatal("подписал не команду")}
	if _,err := NewClient(path,os.Getuid()+1).Sign(t.Context(),record,mac); !errors.Is(err,socket.ErrStranger){t.Fatalf("на сокете чужой: %v, хотя ErrStranger",err)}
}
