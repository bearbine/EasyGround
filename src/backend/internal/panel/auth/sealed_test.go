package auth

import(
	"bytes"
	"errors"
	"strings"
	"testing"
)

//============================

//откроет ток наш ключ и ток с того же девайса
func TestSealedPassword(t *testing.T){
	key,err := PasswordKey(bytes.Repeat([]byte{1},32))
	if err != nil{t.Fatalf("ключ: %v",err)}
	other,err := PasswordKey(bytes.Repeat([]byte{2},32))
	if err != nil{t.Fatalf("чужой ключ: %v",err)}
	device,thief := []byte("девайс"),[]byte("вор")

	sealed,err := SealPassword(key.PublicKey().Bytes(),device,"мой пароль")
	if err != nil || strings.Contains(sealed,"пароль"){t.Fatalf("не заперт: %q %v",sealed,err)}
	if got,err := OpenPassword(key,device,sealed); err != nil || got != "мой пароль"{t.Fatalf("открыл %q %v",got,err)}
	if again,err := SealPassword(key.PublicKey().Bytes(),device,"мой пароль"); err != nil || again == sealed{t.Fatalf("тот же пароль виден по одинаковой каше: %v",err)}

	if _,err := OpenPassword(key,thief,sealed); !errors.Is(err,ErrSealed){t.Errorf("украли и шлют от себя: %v, хотя ErrSealed",err)}
	if _,err := OpenPassword(other,device,sealed); !errors.Is(err,ErrSealed){t.Errorf("чужой ключ: %v, хотя ErrSealed",err)}
	for _,bad := range []string{"","мой пароль",sealed+"AAAA",sealed[:len(sealed)-4]}{
		if _,err := OpenPassword(key,device,bad); !errors.Is(err,ErrSealed){t.Errorf("%q: %v, хотя ErrSealed",bad,err)}
	}
	//порчу каждую букву по одной
	for i,letter := range []byte(sealed){
		broken := []byte(sealed)
		broken[i] = 'A'
		if letter == 'A'{broken[i] = 'B'}
		if _,err := OpenPassword(key,device,string(broken)); !errors.Is(err,ErrSealed){t.Errorf("буква %d испорчена: %v, хотя ErrSealed",i,err)}
	}
}

//шифр менять нельзя, старые клиенты не войдут
func TestSealedPasswordStable(t *testing.T){
	key,err := PasswordKey(bytes.Repeat([]byte{1},32))
	if err != nil{t.Fatalf("ключ: %v",err)}
	sealed := "_Hk1Mu7CIKHx3foQjap56SwiD1brE8_1W6Hw4V7l5Fg2BXMU-wTxIlGDoXTKhk_STxhXae8mjgKLPEY7GplGWXSTGQ"
	if got,err := OpenPassword(key,[]byte("девайс"),sealed); err != nil || got != "мой пароль"{t.Fatalf("старый образец: %q %v",got,err)}
}