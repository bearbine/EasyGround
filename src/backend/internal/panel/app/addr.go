package app

import(
	"errors"
	"fmt"
	"net/netip"
)

var errPublicAddr = errors.New("панель без шифрования работает только на этом пк, например 127.0.0.1:8080")

//пускает только локальные адреса
//пароли пока идут открытым текстом
//localhost не беру вообще
func checkAddr(addr string) error{
	addrPort,err := netip.ParseAddrPort(addr)
	if err != nil || !addrPort.Addr().IsLoopback(){return fmt.Errorf("адрес %q: %w",addr,errPublicAddr)}

	return nil
}