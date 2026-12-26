package fake

import(
	"github.com/bearbine/EasyGround/src/backend/internal/panel/servers"
)

//через нее бегут команды
//тут ломаем все
func (r *Runner) command(do func() error) error{
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.offline{return servers.ErrOffline}
	if err := r.fail; err != nil{r.fail = nil;return err}

	err := do()
	if r.lose{r.lose = false; return servers.ErrOffline}
	return err
}

//некст команда не будет работать
func (r *Runner) FailNext(err error){
	r.mu.Lock()
	defer r.mu.Unlock()
	r.fail = err
}

//некст команда сработает. а ответ в лосс уйдет
func (r *Runner) LoseNext(){
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lose = true
}

//связь
//пропала и вернулась
func (r *Runner) SetOffline(offline bool){
	r.mu.Lock()
	defer r.mu.Unlock()
	r.offline = offline
}

//сервер  упал
func (r *Runner) Crash(id string){
	r.mu.Lock()
	defer r.mu.Unlock()
	if s,err := r.find(id); err == nil{s.state,s.next = servers.Crashed,""}
}

//ушел в фриз
func (r *Runner) Freeze(id string){
	r.mu.Lock()
	defer r.mu.Unlock()
	if s,err := r.find(id); err == nil{s.next = ""}
}