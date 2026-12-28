package watcher

import(
	"context"
	"log/slog"
	"sync"
	"time"
	"errors"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/servers"	
)

const(
	checkEvery = 5*time.Second //как часто обхожу серверы
	hostTimeout = 4*time.Second //скок жду один пк
	raiseOnce = 10*time.Minute //упал снова то больше не поднимаю	
)

//откуда беру сервы
type store interface{
	All(ctx context.Context)([]servers.Server,error)
	Remove(ctx context.Context,id string) error
	Restarted(ctx context.Context,id string) error
}

//че видел
type Seen struct{
	State servers.State //состояние
	At time.Time //когда смотрел
	GaveUp bool //падает ли
}

//упал серв
type fall struct{
	raised time.Time //когда поднял ласт раз
	gaveUp bool//падает ли
}

//вотчер
//следит что бы хочу исполнялось
type Watcher struct{
	store store // база
	runner func(hostID string) servers.Runner //у каждого пк свой раннер
	logger *slog.Logger // лог
	wake chan struct{} //просыпайка
	mu sync.Mutex //замок
	seen map[string]Seen //ид серва = че видел
	falls map[string]fall//ид серва = как упал
}

//==============================================

//новый вотчер
func New(store store,runner func(hostID string) servers.Runner,logger *slog.Logger) *Watcher{
	return &Watcher{
		store:store,
		runner:runner,
		logger:logger,
		wake:make(chan struct{},1),
		seen:make(map[string]Seen),
		falls:make(map[string]fall),
	}
}

//че видел
//false = не смотрел
func (w *Watcher) Seen(id string)(Seen,bool){
	w.mu.Lock()
	defer w.mu.Unlock()
	seen,ok := w.seen[id]

	return seen,ok
}

//просыпайка
//сразу смотрит и забывает ласт падения
func (w *Watcher) Wake(id string){
	w.mu.Lock()
	delete(w.falls,id)
	w.mu.Unlock()

	select{
	case w.wake <- struct{}{}:
	
	default: //уже разбудили деда
	}
}

//можна ли поднять серв
//пока что сделаю так, потом доделаю лучше, уже когда поставлю все другое
//первый раз всегда ок, упал = поднимаб, еще раз упал после первого поднятия = больше не поднимаю
//вообще думаю реализовать целую систему которая автономно будет делать, по этому тут оставляю этот комент
func (w *Watcher) mayRaise(id string) bool{
	w.mu.Lock()
	defer w.mu.Unlock()

	last,started := w.falls[id]
	if !started{w.falls[id] = fall{};return true}
	if last.gaveUp || time.Since(last.raised) < raiseOnce{
		w.falls[id] = fall{gaveUp:true}
		return false
	}
	
	w.falls[id] = fall{raised:time.Now()}

	return true
}

//забытый
//уборка с базы и с памяти
func (w *Watcher) forget(ctx context.Context,id string) error{
	if err := w.store.Remove(ctx,id); err != nil{return err}

	w.mu.Lock()
	defer w.mu.Unlock()

	delete(w.seen,id)
	delete(w.falls,id)

	return nil
}

//работает пока панель жива
func (w *Watcher) Run(ctx context.Context){
	ticker := time.NewTicker(checkEvery)
	defer ticker.Stop()

	for{
		w.check(ctx)
		select{
			case <-ctx.Done()://панель выключают
				return
			case <-ticker.C://прошло 5 сек

			case <-w.wake://разбудили 
		}
	}
}

//обход
func (w *Watcher) check(ctx context.Context){
	list,err := w.store.All(ctx)
	if err != nil{
		if ctx.Err() == nil {w.logger.Error("обход серверов","error",err)}
		return
	}

	byHost := make(map[string][]servers.Server)
	for _,s := range list{byHost[s.HostID] = append(byHost[s.HostID],s)}

	var wg sync.WaitGroup

	for hostID,group := range byHost{
		wg.Go(func(){
			ctx,cancel := context.WithTimeout(ctx,hostTimeout)
			defer cancel()
			for _,s := range group{
				if err := w.fix(ctx,w.runner(hostID),s); err != nil{w.logger.Warn("сервер не такой как хотели","server",s.ID,"host",s.Host,"error",err)}
			}
		})
	}
	wg.Wait()
}

//че хочу и что есть
//не сошлось = раннер в помощь
func (w *Watcher) fix(ctx context.Context, runner servers.Runner,s servers.Server) error{
	state,err := runner.State(ctx,s.ID)
	if errors.Is(err,servers.ErrNotFound){
		if s.Wanted == servers.WantDeleted{return w.forget(ctx,s.ID)}
		state,err = servers.Stopped,runner.Create(ctx,s.ID,s.Port,s.Spec)
	}
	if err != nil{return err}

	up := state == servers.Running || state == servers.Starting
	down := state == servers.Stopped || state == servers.Crashed
	gaveUp := false
	pressed := true
	if s.Wanted == servers.WantRestart && down{
		if err := w.store.Restarted(ctx,s.ID); err != nil{return err}
		s.Wanted = servers.WantRunning
	}

	//нажали start,а он лежит = врубаю
	//нажали start,а он работает = ничего
	//нажали stop,а он работает = вырубаю
	//нажали stop,а он лежит = ничего
	//нажали restart,а он работает = вырубаю
	//нажали restart,а он лежит = дальше как start
	//нажали удалить,а он работает = вырубаю
	//нажали удалить,а он лежит = сношу
	switch{
		case s.Wanted == servers.WantRunning && down:
			gaveUp = !w.mayRaise(s.ID)
			if !gaveUp{err = runner.Create(ctx,s.ID,s.Port,s.Spec)}
			if !gaveUp && err == nil{err = runner.Start(ctx,s.ID)}
		case s.Wanted != servers.WantRunning && up:
			err = runner.Stop(ctx,s.ID)
		case s.Wanted == servers.WantDeleted && down:
			err = runner.Delete(ctx,s.ID)
		default:
			pressed = false
	}
	if pressed{if now,errNow := runner.State(ctx,s.ID); errNow == nil{state = now}}

	w.mu.Lock()
	defer w.mu.Unlock()

	w.seen[s.ID] = Seen{State:state,At:time.Now(),GaveUp:gaveUp}

	return err
}