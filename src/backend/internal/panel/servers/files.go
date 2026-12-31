package servers

import (
	"errors"
	"io"
	"io/fs"
	"regexp"
	"strings"
	"unicode"
)

const MaxFile = 1<<30 //1gb больше не заливаю пока что для тестов
const maxPath = 1000

var ErrInvalidPath = errors.New("путь только внутри папки сервера")
var ErrNoFolder = errors.New("такой папки нет или ее не открыть")
var ErrNoFile = errors.New("такого файла нет")
var ErrInvalidHash = errors.New("хеш это 64 знака sha256")
var ErrBadFile = errors.New("файл дошел не тот, хеш не сошелся")
var ErrRunning = errors.New("сначала выключи сервер")

//хеш
var sha256Text = regexp.MustCompile(`^[0-9a-f]{64}$`)

//файл
type File struct{
	Name string `json:"name"`
	Folder bool `json:"folder"`
	Size int64 `json:"size"` //байт
}

//содержимое файла
type Content struct{
	io.Reader
	io.Closer
	Size int64///байт
}
//=====================================================

//чекаю путь
func CheckPath(path string) error{
	if len(path) > maxPath || !fs.ValidPath(path) || strings.ContainsFunc(path,unicode.IsControl){return ErrInvalidPath}
	return nil
}

//чекаю хеш
func CheckHash(hash string) error{
	if !sha256Text.MatchString(hash) {return ErrInvalidHash}
	return nil
}