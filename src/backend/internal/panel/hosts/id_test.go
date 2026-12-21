package hosts

import (
	"strings"
	"testing"
	"errors"
)

//===============================
//проверка на допустимый uuid и приведение к нижнему регистру
func TestNormalizeID(t *testing.T){
	want := "550e8400-e29b-41d4-a716-446655440000"
	tests := []struct{
		name string
		input string
	}{
		{"lowercase",want},
		{"uppercase",strings.ToUpper(want)},
	}

	for _,tt := range tests{
		t.Run(tt.name,func(t *testing.T){
			got,err := NormalizeID(tt.input)
			if err != nil {t.Fatalf("неожиданная ошибка: %v",err)}
			if got != want{t.Fatalf("ID:получил %q, хотя %q",got,want)}
		})
	}
}
//проверяем UUID которые должны быть отклонены
func TestNormalizeIDRejectsInvalid(t *testing.T){
	tests := []struct{
		name string
		input string
	}{
		{"empty",""},
		{"too_short","550e8400-e29b-41d4-a716"},
		{"too_long","550e8400-e29b-41d4-a716-4466554400000"},
		{"without_hyphens","550e8400e29b41d4a716446655440000"},
		{"wrong_separator","550e8400_e29b-41d4-a716-446655440000"},
		{"invalid_hex","550e8400-e29b-41d4-a716-44665544000g"},
		{"extra_hyphens","550e8400-e29b-41d4-a716-4466554400--"},
		{"surrounding_spaces"," 550e8400-e29b-41d4-a716-446655440000 "},
	}

	for _,tt := range tests{
		t.Run(tt.name,func(t *testing.T){
			got,err := NormalizeID(tt.input)
			if !errors.Is(err,ErrInvalidID){t.Fatalf("ошибка:получил %v, хотя %v",err,ErrInvalidID)}
			if got != ""{t.Fatalf("ID:получил %q, хотя пустую строку",got)}
		})
	}
}

//на любом входе нормализация не паникует
//фазз тесты, фоновые
func FuzzNormalizeID(f *testing.F){
	//начальный корпусс из табличных тестов
	for _,seed := range []string{
		"550e8400-e29b-41d4-a716-446655440000",
		"550E8400-E29B-41D4-A716-446655440000",
		"", "550e8400-e29b-41d4-a716", "550e8400-e29b-41d4-a716-4466554400000",
		"550e8400e29b41d4a716446655440000", "550e8400_e29b-41d4-a716-446655440000",
		"550e8400-e29b-41d4-a716-44665544000g", "550e8400-e29b-41d4-a716-4466554400--",
		" 550e8400-e29b-41d4-a716-446655440000 ",
	}{f.Add(seed)}

	f.Fuzz(func(t*testing.T,input string){
		got,err := NormalizeID(input)
		//отказ ТОЛЬКО с нашей ошибкой
		if err != nil{
			if !errors.Is(err,ErrInvalidID){t.Fatalf("при отказе получил %q,хотя пустую строку",got)}
			if got != ""{t.Fatalf("при отказе %q,хотя пустую строку",got)}

			return
		}
		//принятые ид: 36 байт, дефисы, остальное строчный хекс
		if len(got) != 36{t.Fatalf("длина %d байт, хотя 36:%q",len(got),got)}
		for i := 0; i<len(got);i++{
			c:=got[i]
			switch i{
			case 8,13,18,23:
				if c != '-'{t.Fatalf("позиция %d: %q, хотя дефис в %q", i,c,got)}
			default:
				if !('0' <= c && c <= '9' || 'a' <= c && c <= 'f'){t.Fatalf("позиция %d: %q, хотя строчный hex в %q",i,c,got)}
			}
		}
		//нормализация меняет только регистр
		if !strings.EqualFold(got, input){t.Fatalf("получил %q из %q",got,input)}
		
		again,err := NormalizeID(got)
		if err != nil || again != got{t.Fatalf("повторно получил %q, %v, хотя %q",again,err,got)}
	})
}