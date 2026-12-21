package hosts

import (
	"testing"
	"strings"
	"errors"
	"unicode"
	"unicode/utf8"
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

//на любом входе нормализация не паникует
//фазз тесты, фоновые
func FuzzNormalizeName(f *testing.F){
	//начальный корпус из табличных тестов
	for _,seed := range []string{
		"сервер", "  test test ", "\tserver\n",
		"", " \t\n ", strings.Repeat("я", 100), strings.Repeat("я", 101),
		"сервер\x00", string([]byte{0xff}),
		"a\nb", "ser\u200bver", "host\u202etxt.exe", "\ufeffserver", "a\u2028b",
	}{f.Add(seed)}

	f.Fuzz(func(t *testing.T,input string){
		got,err := NormalizeName(input)
		//отказ ТОЛЬКО с нашей ошибкой
		if err != nil{
			if !errors.Is(err,ErrInvalidName){t.Fatalf("неожиданная ошибка: %v",err)}
			if got != ""{t.Fatalf("при отказе %q, хотя пустую строку",got)}

			return
		}
		//все что принимается это UTF-8 1-100rune
		if !utf8.ValidString(got){t.Fatalf("принят некорректный UTF-8: %q",got)}
		if n := utf8.RuneCountInString(got); n<1 ||n>100 {t.Fatalf("длина %d рун вне 1-100: %q",n,got)}

		//категории проверяем напрямую, без хелпера в name.go
		for _,r := range got{
			if unicode.In(r,unicode.Cc,unicode.Cf,unicode.Zl,unicode.Zp){t.Fatalf("принята запрещенна руна %U, в %q",r,got)}
		}

		if want := strings.TrimSpace(input); got != want {t.Fatalf("получил %q, хотя %q",got,want)}
		
		again,err := NormalizeName(got)
		if err != nil || again != got {t.Fatalf("повторно получил %q, %v, хотя %q",again,err,got)}
	})
}