package proxy

import(
	"log/slog"
	"maps"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/bearbine/EasyGround/src/backend/internal/spamlog"	
)

const(
	perSecond = 500 //запрос на сек
	longestWait = time.Second //скок в очереди
	
	noWait = 100*time.Millisecond
)

//колейка
type queue struct{
	mu sync.Mutex
	turns map[string]time.Time //когда чья очередь
}

//=======================

//скок ждать
//false = забита очередь
func (q *queue) wait(addr string)(time.Duration,bool){

	q.mu.Lock()
	defer q.mu.Unlock()

	now := time.Now()
	turn := q.turns[addr]
	if turn.Before(now){
		maps.DeleteFunc(q.turns,func(_ string,old time.Time)bool{return old.Before(now)})
		turn = now
	}
	if turn.Sub(now) >= longestWait {return 0,false}
	q.turns[addr] = turn.Add(time.Second/perSecond)

	return max(0,turn.Sub(now)-noWait),true
}

//если забита то к ждунам ждать очереди
func limit(logger *slog.Logger,next http.Handler) http.Handler{
	q := &queue{turns:map[string]time.Time{}}
	var refused spamlog.Log

	return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		addr,_,_ := net.SplitHostPort(r.RemoteAddr)
		pause,ok := q.wait(addr)
		if !ok{
			refused.Warn(logger,"слишком много запросов","addr",addr)
			http.Error(w,"слишком много запросов",http.StatusTooManyRequests)
			return
		}
		time.Sleep(pause)
		next.ServeHTTP(w,r)
	})
}