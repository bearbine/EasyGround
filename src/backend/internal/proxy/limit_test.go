package proxy

import(
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

//================================

//заагреный будет слать 2000 сразу
//500 в ждуны остальные получают отказ
func TestLimit(t *testing.T){
	synctest.Test(t,func(t *testing.T){
		var log bytes.Buffer
		handler := limit(slog.New(slog.NewTextHandler(&log,nil)),http.HandlerFunc(func(http.ResponseWriter,*http.Request){}))
		send := func(addr string) int{
			r,w := httptest.NewRequest(http.MethodGet,"/",nil),httptest.NewRecorder()
			r.RemoteAddr = addr
			handler.ServeHTTP(w,r)
			return w.Code
		}

		var evil sync.WaitGroup
		var passed atomic.Int32
		for range 2000{evil.Go(func(){if send("192.0.2.1:5000") == http.StatusOK{passed.Add(1)}})}
		synctest.Wait()

		begin := time.Now()
		for range 50{if code := send("192.0.2.2:5000"); code != http.StatusOK{t.Fatalf("честный: %d",code)}}
		if waited := time.Since(begin); waited != 0{t.Errorf("честный послал 50 подряд и ждал %v",waited)}
		evil.Wait()
		if passed.Load() != perSecond{t.Errorf("злой прошел %d раз, хотя %d",passed.Load(),perSecond)}
		if lines := strings.Count(log.String(),"\n"); lines != 1{t.Errorf("строк в логе %d, хотя 1",lines)}
		if code := send("192.0.2.1:5000"); code != http.StatusOK{t.Errorf("очередь прошла, а ответ %d",code)}
	})
}