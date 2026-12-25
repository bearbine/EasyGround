package audit

import(
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

//==================================================

//создали, прочитали, получили
func TestKeyCreateAndLoad(t *testing.T){
	path := filepath.Join(t.TempDir(),"audit.key")
	if _,err := LoadKey(path); !errors.Is(err,fs.ErrNotExist){t.Fatalf("нет файла: %v,хотя ErrNotExist",err)}

	created,err := CreateKey(path)
	if err != nil{t.Fatalf("создание: %v",err)}
	if len(created) != keySize{t.Fatalf("размер: %d, хотя %d",len(created),keySize)}
	info,err := os.Stat(path)
	if err != nil{t.Fatalf("права: %v",err)}
	if info.Mode().Perm() != 0o600{t.Fatalf("права: %o, хотя 600",info.Mode().Perm())}
	if _,err := CreateKey(path); !errors.Is(err,fs.ErrExist){t.Fatalf("повтор: %v, хотя ErrExist",err)}
	loaded,err := LoadKey(path)
	if err != nil{t.Fatalf("чтение: %v",err)}
	if !bytes.Equal(loaded,created){t.Fatalf("прочитали другой ключ")}
}

//плохой ключ не принимается
func TestLoadKeyRejects(t *testing.T){
	good := strings.Repeat("ab",keySize)
	tests := []struct{
		name string
		text string
		mode os.FileMode
		want error
	}{
		//читать могут другие пользователи ПК
		{"exposed",good,0o644,ErrKeyExposed},
		//пустой файл
		{"empty","",0o600,ErrKeyBroken},
		//короче, чем нужно
		{"short","abcd",0o600,ErrKeyBroken},
		//не похоже на ключ
		{"not_hex",strings.Repeat("я",keySize),0o600,ErrKeyBroken},
	}
	for _,tt := range tests{
		t.Run(tt.name,func(t *testing.T){
			path := filepath.Join(t.TempDir(),"audit.key")
			if err := os.WriteFile(path,[]byte(tt.text),tt.mode); err != nil{t.Fatalf("файл: %v",err)}
			if _,err := LoadKey(path); !errors.Is(err,tt.want){t.Fatalf("ошибка: %v, хотя %v",err,tt.want)}
		})
	}
}