package commands

import(
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bearbine/EasyGround/src/backend/internal/protocol"
)

//===========================================

func TestInbox(t *testing.T){
	inbox,now := NewInbox(),time.Now()
	stop := protocol.Command{ID:"1",Do:protocol.Stop,Until:now.Add(10*time.Second)}

	var taken atomic.Int32
	var wg sync.WaitGroup
	for range 5{
		wg.Go(func(){
			err := inbox.Take(stop,now)
			if err == nil{taken.Add(1);return}
			if !errors.Is(err,protocol.ErrRepeated){t.Errorf("повтор: %v",err)}
		})
	}
	wg.Wait()
	if taken.Load() != 1{t.Fatalf("сделали %d раз, хотя 1",taken.Load())}

	later := now.Add(time.Hour)
	long := protocol.Command{ID:"2",Until:later.Add(time.Hour)}
	fresh := protocol.Command{ID:"3",Until:later.Add(time.Second)}

	err := inbox.Take(stop,later)
	if !errors.Is(err,protocol.ErrExpired){t.Fatalf("старая: %v",err)}
	err = inbox.Take(long,later)
	if !errors.Is(err,protocol.ErrBadMessage){t.Fatalf("долгая: %v",err)}
	err = inbox.Take(fresh,later)
	if err != nil{t.Fatalf("свежая: %v",err)}
	if len(inbox.until) != 1{t.Fatalf("помню %d номеров, хотя 1",len(inbox.until))}
}