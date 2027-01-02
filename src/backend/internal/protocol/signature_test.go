package protocol

import(
	"crypto/ed25519"
	"errors"
	"testing"
)

//=====================

//подпись годится ток своему пк
//в свой звонок
func TestCheckSign(t *testing.T){
	public,private,err := ed25519.GenerateKey(nil)
	if err != nil{t.Fatalf("ключ: %v",err)}
	stranger,_,err := ed25519.GenerateKey(nil)
	if err != nil{t.Fatalf("чужой ключ: %v",err)}
	text := []byte(`{"do":"stop"}`)
	row := AddSign(ed25519.Sign(private,TextToSign("пк","звонок",text)),text)

	if got,err := CheckSign(public,"пк","звонок",row); err != nil || string(got) != string(text){t.Fatalf("своя: %s %v",got,err)}
	tests := []struct{
		name string
		key ed25519.PublicKey
		host,call string
		row string
	}{
		{"подписал не кипер",stranger,"пк","звонок",string(row)},
		{"другому пк",public,"сосед","звонок",string(row)},
		{"из прошлого звонка",public,"пк","другой",string(row)},
		{"поменяли",public,"пк","звонок",string(row[:len(row)-6])+`start"}`},
		{"без подписи",public,"пк","звонок",string(text)},
		{"пусто",public,"пк","звонок",""},
	}
	for _,tt := range tests{
		if _,err := CheckSign(tt.key,tt.host,tt.call,[]byte(tt.row)); !errors.Is(err,ErrForged){t.Errorf("%s: %v, хотя ErrForged",tt.name,err)}
	}
}