package servers

import(
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

const maxCommand = 300 //скок знаков в команде

var ErrInvalidCommand = errors.New("до 300 знаков")

//===============================================

//чекаю команду для консоли
func CheckCommand(text string)(string,error){
	text = strings.TrimSpace(text)
	length := utf8.RuneCountInString(text)
	if !utf8.ValidString(text) || length == 0 || length > maxCommand || strings.ContainsFunc(text,unicode.IsControl){return "",ErrInvalidCommand}

	return text,nil
}