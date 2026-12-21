package hosts

import (
	"testing"
	"strings"
	"errors"
)

//=========================
//проверяем удаление пробелов по краям
func TestNormalizeNameTrimsSpace(t *testing.T){
	got,err := NormalizeName("  test test ")
	if err != nil {t.Fatalf("неожиданная ошибка: %v",err)}
	if got != "test test"{t.Fatalf("Name:получил %q, хотя %q",got,"test test")}
}

//проверяем что пробелы обрезаются а не отклоняются
func TestNormalizeNameTrimsEdgeControlSpace(t *testing.T){
	got,err := NormalizeName("\tserver\n")
	if err != nil{t.Fatalf("неожиданная ошибка: %v",err)}
	if got != "server"{t.Fatalf("получил %q, хотя %q",got,"server")}
}

//проверяем нейм которые должны быть отклонены
func TestNormalizeNameRejectsInvalid(t *testing.T){
	tests := []struct{
		name string
		input string
	}{
		//пустое название
		{"empty", ""},
		//оберзка пробелов по краям
		{"whitespace", " \t\n "},
		//больше 100 символов, уже руны а не байты
		{"too_long", strings.Repeat("я", 101)},
		//нулевой символ обрезает строку
		{"nul", "сервер\x00"},
		//байты некорректным утф8
		{"invalid_utf8", string([]byte{0xff})},
		//перевод строки внутри ломает логи и вывод в терминале
		{"newline_inside", "a\nb"},
		//звуковой сигнал терминала, управляющий символ
		{"bell", "server\u0007"},
		//невидимый пробел делает двойника имени
		{"zero_width_space","ser\u200bver"},
		//смена направления текста подделывет отображаемое разширение
		{"rtl_override","host\u202etxt.exe"},
		//невидимая метка порядка байтов
		{"bom","\ufeffserver"},
		//разделитель строк юникода
		{"line_separator", "a\u2028b"},
	}

	for _,tt := range tests {
		t.Run(tt.name, func(t *testing.T){
			_, err := NormalizeName(tt.input)
			if !errors.Is(err, ErrInvalidName) {
			t.Fatalf("ошибка: получил %v,хотя %v",err, ErrInvalidName)}
		})
	}
}
//проверяем нейм граница длины
func TestNormalizeNameAcceptsBoundaryLengths(t *testing.T){
	tests := []struct{
		name string
		input string
	}{
		{"one_character", "я"},
		{"hundred_characters", strings.Repeat("я", 100)},
	}

	for _,tt := range tests{
		t.Run(tt.name, func(t *testing.T){
			got,err := NormalizeName(tt.input)
			if err != nil {t.Fatalf("неожиданная ошибка: %v",err)}
			if got != tt.input{t.Fatalf("Name:получил %q, хотя %q",got,tt.input)}
		})
	}
}