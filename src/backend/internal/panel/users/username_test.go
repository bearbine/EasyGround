package users

import(
	"errors"
	"strings"
	"testing"
)

//===========================
//проверяем приведение к нижнему регистур
func TestNormalizeUsername(t *testing.T){
	tests := []struct{
		name string
		input string
		want string
	}{
		{"lowercase","admin","admin"},
		//заглавные приводим: Admin и admin это одна учетка
		{"uppercase","Admin","admin"},
		{"digits_and_signs","game_admin-2","game_admin-2"},
		{"min_length","abc","abc"},
		{"max_length",strings.Repeat("a",32),strings.Repeat("a",32)},
	}
	
	for _,tt := range tests{
		t.Run(tt.name,func(t *testing.T){
			got,err := NormalizeUsername(tt.input)
			if err != nil{t.Fatalf("неожиданная ошибка: %v",err)}
			if got != tt.want{t.Fatalf("username: получил %q, хотя %q",got,tt.want)}
		})
	}
}

//проверяем имена которые должны быть отклонены
func TestNormalizeUsernameRejectsInvalid(t *testing.T){
	tests := []struct{
		name string
		input string
	}{
		{"empty",""},
		{"short","ab"},
		{"long",strings.Repeat("a",33)},
		{"space","ad min"},
		{"edge_space"," admin"},
		{"cyrillic","\u0430dmin"},
		{"kelvin_sign","\u212Aing"},
		{"dot","ad.min"},
		{"invalid_utf8","adm"+string([]byte{0xff})+"in"},
	}

	for _,tt := range tests{
		t.Run(tt.name, func(t *testing.T){
			got,err := NormalizeUsername(tt.input)
			if !errors.Is(err,ErrInvalidUsername){t.Fatalf("ошибка: получил %v, хотя %v", err,ErrInvalidUsername)}
			if got != ""{t.Fatalf("Username: получил %q, хотя пустую строку", got)} 
		})
	}
}