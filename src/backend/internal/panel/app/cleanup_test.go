package app

import(
	"context"
	"errors"
	"log/slog"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

//считаю чистки, первая всегда падает
type fakeCleaner struct{calls atomic.Int64}

func(c *fakeCleaner) DeleteEnded(ctx context.Context)(int64,error){
	if c.calls.Add(1) == 1{return 0,errors.New("база недоступна")}
	return 3,nil
}

//=================================

//чистка идет при запуске и раз в сутки
//сбой не остановит
func TestCleanSessions(t *testing.T){
	synctest.Test(t,func(t *testing.T){
		cleaner := &fakeCleaner{}
		ctx,cancel := context.WithCancel(t.Context())
		defer cancel()
		go cleanSessions(ctx,cleaner,slog.New(slog.DiscardHandler))

		synctest.Wait()
		if calls := cleaner.calls.Load(); calls != 1{t.Fatalf("при запуске: чисток %d, хотя 1",calls)}
		time.Sleep(24*time.Hour)
		synctest.Wait()
		if calls := cleaner.calls.Load(); calls != 2{t.Fatalf("через сутки: чисток %d, хотя 2",calls)}
		
		cancel()
		time.Sleep(48*time.Hour)
		if calls := cleaner.calls.Load(); calls != 2{t.Fatalf("после остановки: чисток %d, хотя 2",calls)}
	})
}