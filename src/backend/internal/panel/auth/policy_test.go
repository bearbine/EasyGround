package auth

import(
	"errors"
	"strings"
	"testing"
)

//======================================
//подходящие пароли принимаются как есть
func TestValidatePassword(t *testing.T){
	cases := []struct{
		name string
		password string
	}{
		//ровно минимум
		{"min_length",strings.Repeat("a",15)},
		//ровно максимум
		{"max_length",strings.Repeat("a",128)},
		//кириллица: 15 символов но 30 байт
		{"cyrillic",strings.Repeat("ж",15)},
		//пробелы внутри и по краям это часть пароля, не обрезаем
		{"spaces","  correct horse battery  "},
	}
	for _,tc := range cases{
		t.Run(tc.name,func(t *testing.T){
			if err := ValidatePassword(tc.password); err != nil{t.Fatalf("неожиданная ошибка: %v",err)}
		})
	}
}

//неподходящие пароли отклоняются одной ошибкой
func TestValidatePasswordRejectsInvalid(t *testing.T){
	cases := []struct{
		name string
		password string
	}{
		//пустой
		{"empty",""},
		//на один короче минимума
		{"short",strings.Repeat("a",14)},
		//кириллица: 14 символов но 28 байт, считаем символы а не байты
		{"short_cyrillic",strings.Repeat("ж",14)},
		//на один длиннее максимума
		{"long",strings.Repeat("a",129)},
		//битый UTF-8: по длине проходит, ловим только проверкой кодировки
		{"invalid_utf8",strings.Repeat("a",15)+string([]byte{0xff})},
	}
	for _,tc := range cases{
		t.Run(tc.name,func(t *testing.T){
			if err := ValidatePassword(tc.password); !errors.Is(err,ErrInvalidPassword){t.Fatalf("получил %v, хотя ErrInvalidPassword",err)}
		})
	}
}