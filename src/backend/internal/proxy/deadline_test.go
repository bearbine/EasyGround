package proxy

import(
	"bytes"
	"io"
	"net"
	"net/http"
	"testing"
	"time"
)

//=======================

//сервер 200 мс
//клиент просит и молчит
func askSlowly(t *testing.T,handler http.HandlerFunc) net.Conn{
	t.Helper()
	listener,err := net.Listen("tcp","127.0.0.1:0")
	if err != nil{t.Fatalf("порт: %v",err)}
	server := &http.Server{Handler:handler,ReadHeaderTimeout:time.Second}
	t.Cleanup(func(){_ = server.Close()})
	go func(){_ = server.Serve(deadlineListener{listener,200*time.Millisecond})}()

	conn,err := net.Dial("tcp",listener.Addr().String())
	if err != nil{t.Fatalf("клиент: %v",err)}
	t.Cleanup(func(){_ = conn.Close()})
	if _,err := io.WriteString(conn,"GET / HTTP/1.0\r\n\r\n"); err != nil{t.Fatalf("запрос: %v",err)}

	return conn
}

//ответ не читает совсем
func TestDeadlineStuck(t *testing.T){
	done := make(chan struct{})
	askSlowly(t,func(w http.ResponseWriter,r *http.Request){
		defer close(done)
		for{if _,err := w.Write(make([]byte,1<<20)); err != nil{return}}
	})
	select{
	case <-done:
	case <-time.After(5*time.Second): t.Fatal("клиент не читает, а соединение держим")
	}
}

//консоль долго молчит
func TestDeadlineQuiet(t *testing.T){
	conn := askSlowly(t,func(w http.ResponseWriter,r *http.Request){
		_,_ = io.WriteString(w,"первая ")
		_ = http.NewResponseController(w).Flush()
		time.Sleep(600*time.Millisecond)
		_,_ = io.WriteString(w,"вторая")
	})
	got,err := io.ReadAll(conn)
	if err != nil || !bytes.HasSuffix(got,[]byte("первая вторая")){t.Fatalf("%q %v",got,err)}
}