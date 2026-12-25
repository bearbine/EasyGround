package app

import(
	"bytes"
	"context"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/audit"
)

type fakeAuditChecker struct{
	asked chan int64
	answer chan error
}

func(c fakeAuditChecker) Check(ctx context.Context,from audit.Point)(audit.Point,error){
	c.asked <- from.ID
	return audit.Point{ID:57,MAC:bytes.Repeat([]byte{7},32)},<-c.answer
}

//===============================================================

//глобальный тест аудита
func TestGuardAudit(t *testing.T){
	checkpoint := filepath.Join(t.TempDir(),"audit.checkpoint")
	synctest.Test(t,func(t *testing.T){
		var logs bytes.Buffer
		store := fakeAuditChecker{make(chan int64),make(chan error)}
		ctx,cancel := context.WithCancel(t.Context())
		defer cancel()
		go guardAudit(ctx,store,checkpoint,slog.New(slog.NewTextHandler(&logs,nil)))

		expect := func(want int64,answer error){
			t.Helper()
			if got := <-store.asked; got != want{t.Fatalf("проверка с записи %d, хотя с %d",got,want)}
			store.answer <- answer
		}
		start := time.Now()
		expect(0,nil)
		expect(0,nil)
		for range guardFullEvery/guardEvery{expect(57,nil)}
		expect(0,nil)
		if passed := time.Since(start); passed != guardFullEvery{t.Fatalf("прошло %v, хотя %v",passed,guardFullEvery)}
		expect(57,audit.ErrBroken)
		expect(57,nil)
		if !strings.Contains(logs.String(),"аудит не сошелся"){t.Fatalf("подделки нет в логе: %s",&logs)}
	})
}