package socket

import(
	"errors"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"testing"
)

//=======================================

//сокет только для бро
func TestSocket(t *testing.T){
	bro,stranger := os.Getuid(),os.Getuid()+1
	dir := t.TempDir()

	//открываю и пишу каждому кого пустил
	open := func(name string,uid int) error{
		listener,err := Listen(filepath.Join(dir,name),uid,slog.New(slog.DiscardHandler))
		if err != nil{return err}
		t.Cleanup(func(){_ = listener.Close()})
		go func(){
			for{
				conn,err := listener.Accept()
				if err != nil{return}
				_,_ = conn.Write([]byte("бро"))
				_ = conn.Close()
			}
		}()
		return nil
	}

	//звоню и слушаю че сказали
	call := func(name string,uid int)(string,error){
		conn,err := Dial(t.Context(),filepath.Join(dir,name),uid)
		if err != nil{return "",err}
		defer func(){_ = conn.Close()}()
		text,_ := io.ReadAll(conn)
		return string(text),nil
	}
	//======

	//файл от упавшего линка
	old,err := net.ListenUnix("unix",&net.UnixAddr{Name:filepath.Join(dir,"link")})
	if err != nil{t.Fatalf("старый сокет: %v",err)}
	old.SetUnlinkOnClose(false)
	_ = old.Close()
	if err := open("link",bro); err != nil{t.Fatalf("после падения: %v",err)}
	if info,err := os.Stat(filepath.Join(dir,"link")); err != nil || info.Mode().Perm() != 0o600{t.Errorf("права не 600: %v",err)}
	if text,err := call("link",bro); text != "бро"{t.Errorf("бро не пустил: %q %v",text,err)}
	if _,err := call("link",stranger); !errors.Is(err,ErrStranger){t.Errorf("подставной линк: %v, хотя ErrStranger",err)}
	if err := open("link",bro); !errors.Is(err,ErrBusy){t.Errorf("второй линк: %v, хотя ErrBusy",err)}

	//тут бро это другой юзер
	if err := open("other",stranger); err != nil{t.Fatalf("сокет другого: %v",err)}
	if text,_ := call("other",bro); text != ""{t.Error("чужого пустил")}

	//обычный файл не трогаю
	world := filepath.Join(dir,"world")
	if err := os.WriteFile(world,[]byte("мир"),0o600); err != nil{t.Fatalf("файл мира: %v",err)}
	_ = open("world",bro)
	if text,_ := os.ReadFile(world); string(text) != "мир"{t.Error("стер обычный файл")}
}