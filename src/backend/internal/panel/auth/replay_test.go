package auth

import(
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"	
)

//=========================================

//одна слюна = один раз
func TestUsedProofs(t *testing.T){
	synctest.Test(t,func(t *testing.T){
		used := NewUsedProofs()
		start := time.Now()
		proof := Proof{KeyHash:[]byte("key-1"),ID:"1",IssuedAt:start}

		var passed atomic.Int32
		var wg sync.WaitGroup
		for range 10{
			wg.Go(func(){
				if used.Use(proof) == nil{passed.Add(1)}
			})
		}
		wg.Wait()
		if passed.Load() != 1{t.Fatalf("прошло %d, хотя 1",passed.Load())}

		if err := used.Use(Proof{KeyHash:[]byte("key-1"),ID:"2",IssuedAt:start}); err != nil{t.Fatalf("другой номер: %v",err)}
		if err := used.Use(Proof{KeyHash:[]byte("key-2"),ID:"1",IssuedAt:start}); err != nil{t.Fatalf("другое устройство: %v",err)}
		if err := used.Use(Proof{KeyHash:[]byte("key-1"),ID:"3",IssuedAt:start.Add(-time.Second)}); !errors.Is(err,ErrInvalidProof){t.Fatalf("до запуска: %v, хотя ErrInvalidProof",err)}
		time.Sleep(proofWindow+time.Second)
		if err := used.Use(proof); !errors.Is(err,ErrInvalidProof){t.Fatalf("после чистки: %v, хотя ErrInvalidProof",err)}
		if len(used.until) != 0{t.Fatalf("в списке %d, хотя 0",len(used.until))}
	})
	
}