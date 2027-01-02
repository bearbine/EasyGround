package proxy

import(
	"net"
	"time"
)

const slowClient = time.Minute //скок жду

//каждому соединению ставит срок
type deadlineListener struct{
	net.Listener
	wait time.Duration
}

//соединение со сроком
type deadlineConn struct{
	*net.TCPConn
	wait time.Duration
}

//============================================

//новое соединение
func (l deadlineListener) Accept()(net.Conn,error){
	conn,err := l.Listener.Accept()
	if err != nil{return nil,err}

	return deadlineConn{conn.(*net.TCPConn),l.wait},nil
}

//ответ не забирают = рву
//срок на каждый кусок
func (c deadlineConn) Write(text []byte)(int,error){
	_ = c.SetWriteDeadline(time.Now().Add(c.wait))

	return c.TCPConn.Write(text)
}