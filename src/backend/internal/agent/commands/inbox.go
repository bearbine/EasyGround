package commands

import(
	"fmt"
	"maps"
	"sync"
	"time"

	"github.com/bearbine/EasyGround/src/backend/internal/protocol"
)

//дольше минуты команда не живет
const maxLife = time.Minute

//ящик для команд от панели
//помнит номера
//только когда не просрочена команда
type Inbox struct{
	mu sync.Mutex
	until map[string]time.Time //до скольки помнить
}

//=======================================================

//новый инбокс
func NewInbox() *Inbox{return &Inbox{until:make(map[string]time.Time)}}

//пришла команда
//делаю или не делаю
func (i *Inbox) Take(c protocol.Command,now time.Time) error{
	if now.After(c.Until){return protocol.ErrExpired}
	if c.Until.Sub(now) > maxLife{return fmt.Errorf("%w: срок больше минуты",protocol.ErrBadMessage)}

	i.mu.Lock()
	defer i.mu.Unlock()

	maps.DeleteFunc(i.until,func(_ string,until time.Time) bool{return now.After(until)})
	if _,was := i.until[c.ID]; was{return protocol.ErrRepeated}
	i.until[c.ID] = c.Until

	return nil
}