package link

import(
	"context"
	"io"
	"log/slog"
	"net"
	"time"	
)

const dialTime = 10*time.Second //скок жду панель

//===================================

//провод от раннера до панели
func connect(ctx context.Context,runner net.Conn,addr string,logger *slog.Logger){
	ctx,cut := context.WithCancel(ctx)
	defer cut()
	context.AfterFunc(ctx,func(){_ = runner.Close()})

	panel,err := (&net.Dialer{Timeout: dialTime}).DialContext(ctx,"tcp",addr)
	if err != nil{logger.Warn("панель не отвечает","error",err);return}
	context.AfterFunc(ctx,func(){_ = panel.Close()})

	go func(){
		defer cut()
		_,_ = io.Copy(panel,runner)
	}()
	_,_ = io.Copy(runner,panel)
}

//жду раннера
func Run(ctx context.Context,runners net.Listener,panel string, logger *slog.Logger) error{
	context.AfterFunc(ctx,func(){_ = runners.Close()})

	for{
		runner,err := runners.Accept()
		if ctx.Err() != nil{return nil}
		if err != nil{return err}
		
		go connect(ctx,runner,panel,logger)
	}
}