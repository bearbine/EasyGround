package audit

import(
	"bytes"
	"encoding/hex"
	"net/netip"
	"testing"
	"time"	
)

//что то изменили в аудите
func TestRecordMAC(t *testing.T){
	key,prev := []byte("test-key"),[]byte("prev-mac")
	record := Record{
		CreatedAt:time.Date(2026,time.December,25,12,0,0,123456000,time.UTC),
		Event:UserDisable,
		Success:true,
		Username:"admin",
		Addr:netip.MustParseAddr("192.0.2.1"),
		Target:"roma",
	}
	good := record.MAC(key,prev)

	same := record
	same.CreatedAt = record.CreatedAt.In(time.FixedZone("Warsaw",3600))
	if !bytes.Equal(same.MAC(key,prev),good){t.Fatal("хеш зависит от часового пояса")}

	tests := []struct{
		name string
		change func(r *Record)
	}{
		{"time",func(r *Record){r.CreatedAt = r.CreatedAt.Add(time.Microsecond)}},
		{"event",func(r *Record){r.Event = UserEnable}},
		{"success",func(r *Record){r.Success = false}},
		{"username",func(r *Record){r.Username = "other"}},
		{"addr",func(r *Record){r.Addr = netip.MustParseAddr("192.0.2.2")}},
		{"target",func(r *Record){r.Target = "petya"}},
	}
	for _,tt := range tests{
		t.Run(tt.name,func(t *testing.T){
			changed := record
			tt.change(&changed)
			if bytes.Equal(changed.MAC(key,prev),good){t.Fatal("поле изменили, а хеш прежний")}
		})
	}
	
	if bytes.Equal(record.MAC([]byte("other-key"),prev),good){t.Fatal("хеш не зависит от ключа")}
	if bytes.Equal(record.MAC(key,nil),good){t.Fatal("хеш не зависит от прошлой записи")}
}

//способ подсчета менять нельзя
func TestRecordMACStable(t *testing.T){
	record := Record{CreatedAt:time.Unix(0,0),Event:UserCreate,Username:"admin",Addr:netip.MustParseAddr("192.0.2.1")}
	want := "0879bc5a52c53efa6bfaafc87f96d3ce25b63c300a518f0ba4a8bee621fe95bd"
	if got := hex.EncodeToString(record.MAC([]byte("test-key"),nil)); got != want{t.Fatalf("хеш: %s, хотя %s",got,want)}
}