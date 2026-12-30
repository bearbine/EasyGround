package docker

import(
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/servers"
)

const(
	keep = "keep" //если есть = держу включенным
	lookEvery = 5*time.Second //как часто смотрю
	raiseOnce = 10*time.Minute 
)

//===============================================

//держать включенным
func (r *Runner) hold(id string) error{return r.folders.WriteFile(filepath.Join(id,keep),nil,0o600)}

//больше не держу включенным
func (r *Runner) release(id string) error{
	err := r.folders.Remove(filepath.Join(id,keep))
	if errors.Is(err,os.ErrNotExist){return nil}

	return err
}

//смотрю вокруг
//так званый обход
//всех кто под кееп
func (r *Runner) lookAround(ctx context.Context){
	list,err := fs.ReadDir(r.folders.FS(),".")
	if err != nil{r.logger.Error("папка серверов","error",err); return}

	for _,folder := range list{
		id := folder.Name()
		if _,err := r.folders.Stat(filepath.Join(id,keep)); err != nil{continue}
		if err := r.raise(ctx,id); err != nil && ctx.Err() == nil {r.logger.Warn("не поднял сервер","server",id,"error",err)}
	}
}

//рейс
//я очень люблю покер
func (r *Runner) raise(ctx context.Context,id string) error{
	state,err := r.State(ctx,id)
	if errors.Is(err,servers.ErrNotFound){return errors.Join(err,r.release(id))}
	if err != nil || !down(state){return err}

	if last,was := r.raised.Load(id); was && time.Since(last.(time.Time)) < raiseOnce{
		r.logger.Warn("сервер снова упал, больше не поднимаю","server",id)
		return r.release(id)
	}
	r.raised.Store(id,time.Now())
	r.logger.Info("сервер лежит, поднимаю","server",id,"state",state)

	return r.Start(ctx,id)
}

//КЕЕП пока раннер жив
func (r *Runner) Keep(ctx context.Context){
	tick := time.NewTicker(lookEvery)
	defer tick.Stop()

	for{
		r.lookAround(ctx)
		select{
		case <-tick.C:
		case <-ctx.Done():
			return
		}
	}
}
