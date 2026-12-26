package auth

import(
	"crypto/sha256"
	"maps"
	"sync"
	"time"
)

//помню слюну
//перезапуск = на ново
type UsedProofs struct{
	mu sync.Mutex
	started time.Time //слюна старше не естса
	cleaned time.Time //сплевываю харчу
	until map[[32]byte]time.Time //хеш номера
}

func NewUsedProofs() *UsedProofs{
	now := time.Now()
	return &UsedProofs{started:now.Truncate(time.Second),cleaned:now,until:make(map[[32]byte]time.Time)}
}

//==========================================

//отмечаю слюну юзаной
//вызывать после проверки токена
func (u *UsedProofs) Use(proof Proof) error{
	id := sha256.Sum256([]byte(string(proof.KeyHash)+proof.ID))
	until := proof.IssuedAt.Add(proofWindow)

	u.mu.Lock()
	defer u.mu.Unlock()
	now := time.Now()

	//раз в минуту сплевываю
	if now.Sub(u.cleaned) >= proofWindow{
		maps.DeleteFunc(u.until,func(_ [32]byte,until time.Time)bool{return now.After(until)})
		u.cleaned = now
	}
	_,used := u.until[id]
	if used || now.After(until) || proof.IssuedAt.Before(u.started){return ErrInvalidProof}
	u.until[id] = until
	
	return nil
}