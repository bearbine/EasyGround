package keeper

import(
	"bytes"
	"errors"
	"log/slog"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/audit"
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