package socket

import(
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"syscall"
)

var(
	ErrBusy = errors.New("сокет уже занят")
	ErrStranger = errors.New("на сокете чужой")
)

//вход только для бро
type entrance struct{
	net.Listener
	uid int //какой бро
	logger *slog.Logger
}

//============================================================

//спрашиваю у линукса
//кто стучит к нам
func check(conn net.Conn,uid int) error{
	raw,err := conn.(*net.UnixConn).SyscallConn()
	if err != nil{return err}

	var who *syscall.Ucred
	var errWho error
	err = raw.Control(func(fd uintptr){who,errWho = syscall.GetsockoptUcred(int(fd),syscall.SOL_SOCKET,syscall.SO_PEERCRED)})
	if err := errors.Join(err,errWho); err != nil{return err}
	if int(who.Uid) != uid{return fmt.Errorf("%w: юзер %d",ErrStranger,who.Uid)}

	return nil
}

//звоню и смотрю кто там
func Dial(ctx context.Context,path string,uid int)(net.Conn,error){
	conn,err := (&net.Dialer{}).DialContext(ctx,"unix",path)
	if err != nil{return nil,err}
	if err := check(conn,uid); err != nil{_ = conn.Close();return nil,err}

	return conn,nil
}

//открываю сокет
func Listen(path string,uid int,logger *slog.Logger)(net.Listener,error){
	if info,err := os.Lstat(path); err == nil && info.Mode().Type() == os.ModeSocket{
		if old,err := net.Dial("unix",path); err == nil{_ = old.Close(); return nil,ErrBusy}
		_ = os.Remove(path)
	}
	listener,err := net.Listen("unix",path)
	if err != nil{return nil,err}
	if err := os.Chmod(path,0o600); err != nil{_ = listener.Close(); return nil,err}

	return &entrance{Listener:listener,uid:uid,logger:logger},nil
}

//пускаю только бро
func(e *entrance) Accept()(net.Conn,error){
	for{
		conn,err := e.Listener.Accept()
		if err != nil{return nil,err}
		err = check(conn,e.uid)
		if err == nil{return conn,nil}
		_ = conn.Close()
		
		e.logger.Warn("на сокет не пустил","error",err)
	}
}