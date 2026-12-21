package hosts

import (
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

// название хоста не прошло проверку
var ErrInvalidName = errors.New("некореектное название хоста")

//запрещенные в названии
func isForbiddenNameRune(r rune) bool{return unicode.In(r,unicode.Cc,unicode.Cf,unicode.Zl,unicode.Zp)}
//============================
//убираем пробелы по краям и проверяем название хоста
func NormalizeName(name string)(string,error){
	//отклоянем ненорм UTF-8
	if !utf8.ValidString(name){return "", ErrInvalidName}
	//обрезаем края для пустого имени
	name = strings.TrimSpace(name)
	length := utf8.RuneCountInString(name)
	if length <1 || length >100 {return "", ErrInvalidName}
	if strings.ContainsFunc(name, isForbiddenNameRune){return "", ErrInvalidName}

	return name,nil
}
