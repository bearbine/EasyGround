package servers

import(
	"errors"
	"io/fs"
	"strings"
	"unicode"
)

const maxPath = 1000

var ErrInvalidPath = errors.New("путь только внутри папки сервера")
var ErrNoFolder = errors.New("такой папки нет или ее не открыть")

//файл
type File struct{
	Name string `json:"name"`
	Folder bool `json:"folder"`
	Size int64 `json:"size"` //байт
}

//=====================================================

//чекаю путь
func CheckPath(path string) error{
	if len(path) > maxPath || !fs.ValidPath(path) || strings.ContainsFunc(path,unicode.IsControl){return ErrInvalidPath}
	return nil
}