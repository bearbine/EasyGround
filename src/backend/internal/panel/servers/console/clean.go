package console

import(
	"regexp"
	"strings"
	"unicode"
)

//max строка
const maxLine = 1000

var colors = regexp.MustCompile(`\x1b\[[0-9;]*[A-Za-z]`)

//чистка строки от сервера
func Clean(text string) string{
	text = colors.ReplaceAllString(text,"")
	text = strings.Map(func(r rune) rune{
		if unicode.IsControl(r) && r != '\t'{return -1}
		return r
	},strings.ToValidUTF8(text,"?"))
	if len(text) > maxLine{text = strings.ToValidUTF8(text[:maxLine],"")+"..."}

	return text
}