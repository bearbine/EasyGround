package docker

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/bearbine/EasyGround/src/backend/internal/agent/rules"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/servers"
)

const(
	player = 1000 //юзер внутри конта
	gameTCP = "25565/tcp" //порт майна внутри

	prefix = "easyground-" //префикс до имени

	trash = "trash" //корзинка
	keepTrash = 7*24*time.Hour //скок могу лежать в корзине
	cleanEvery = time.Hour //для заглядки

	sweeper = "sweeper" //уборщик
	sweeperJava = 21 //образ для уборщика

	dataDir = "/data" //папка сервера внутри
	workDir = dataDir+"/server" //тут майн живет

	tmpRules = "rw,exec,nosuid,nodev,size=128m" //временная папка
	onlyHere = "127.0.0.1" //пока только этот пк
	memoryLabel = "easyground.memory" //скок гб дал
	logSize = "10m" //больше лог не растет
)	

const(
	pullTime = 30*time.Minute //скок даю на образ
	startTime = 10*time.Minute
	
	codeAsked = 143 //вышел потому что докер попросил
)


//раннер через докер
type Runner struct{
	docker *client
	folders *os.Root //папка со всеми сервами
	rulesPath string //где правила 
	rules rules.Rules //правила
	rulesMu sync.Mutex
	mu sync.Mutex //запуски по одному
	sweeping sync.Mutex //уборщик
	lock func(ctx context.Context,memory int) error //замок от линукса
	pulling sync.Map //какие образы щас качаю
	servers sync.Map
	raised sync.Map //ид серва (когда сам поднял)
	minute time.Duration //в тесте короче
	logger *slog.Logger
	command func(servers.Spec) []string//че запустить внутри
}

//как запустить майн
func (r *Runner) java(spec servers.Spec) []string{
	return []string{"java",fmt.Sprintf("-XX:MaxRAMPercentage=%d",r.fresh().JavaMemory),"-jar",spec.Jar,"nogui"}
}

//где конт в докере
func container(id string) string{return "/containers/"+prefix+id}

//нет конта нет серва
func known(err error) error{
	if errors.Is(err,errMissing){return fmt.Errorf("%w: %w",servers.ErrNotFound,err)}
	return err
}

//выкл
func down(state servers.State) bool{return state == servers.Stopped || state == servers.Crashed}

//врубаю
func (r *Runner) Start(ctx context.Context,id string) error{
	state,err := r.State(ctx,id)
	if err != nil{return err}
	if !down(state){return r.hold(id)}

	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.fits(ctx,id); err != nil {return err}

	if err := r.hold(id); err != nil {return err}
	r.server(id).forget()
	if _,err := r.connect(ctx,id,false); err != nil{return err}

	return known(r.docker.ask(ctx,"POST",container(id)+"/start",nil,nil))
}

//где сеть
func network(id string) string{return "/networks/"+prefix+id}

//образ с нужной джавой
func (r *Runner) javaImage(java int) string{return strings.ReplaceAll(r.fresh().Image,"{java}",strconv.Itoa(java))}

//какую папку видно внутри
func (r *Runner) mounts(folder string) []any{return []any{map[string]any{"Type":"bind","Source":filepath.Join(r.folders.Name(),folder),"Target":dataDir}}}


//======================================================================

//новый раннер
func New(socket string, uid int, folder,rulesPath string,logger *slog.Logger)(*Runner,error){
	rule,err := rules.Load(rulesPath)
	if err != nil {return nil,err}
	if err := os.MkdirAll(folder,0o700); err != nil{return nil,err}
	folders,err := os.OpenRoot(folder)
	if err != nil{return nil,err}

	r := &Runner{docker:newClient(socket,uid),folders:folders,rulesPath:rulesPath,rules:rule,lock:setLock,minute:time.Minute,logger:logger}
	r.command = r.java

	return r,nil
}

//бокс для серва
func (r *Runner) box(id string,port int,spec servers.Spec) map[string]any{
	memory := int64(spec.Memory)<<30

	return map[string]any{
		"Image":r.javaImage(spec.Java),
		"Entrypoint":r.command(spec),
		"User":fmt.Sprintf("%d:%d",player,player),//не рут
		"WorkingDir":workDir,
		"OpenStdin":true,//сюда пойдут команды
		"Labels":map[string]string{memoryLabel:strconv.Itoa(spec.Memory)},
		"ExposedPorts":map[string]any{gameTCP:struct{}{}},
		"HostConfig":map[string]any{
			"Memory":memory,
			"MemorySwap":memory,//без подкачки
			"NanoCpus":int64(spec.Cores)*1e9,
			"PidsLimit":r.fresh().Processes,
			"CgroupParent":lockName,//общий замок	
			"NetworkMode":prefix+id,
			"CapDrop":[]string{"ALL"},
			"SecurityOpt":[]string{"no-new-privileges"},
			"ReadonlyRootfs":true,//писать ток в свою папку
			"Tmpfs":map[string]string{"/tmp":tmpRules},
			"Mounts": r.mounts(id),
			"PortBindings":map[string]any{gameTCP:[]any{map[string]string{"HostIp":onlyHere,"HostPort":strconv.Itoa(port)}}},
			"LogConfig":map[string]any{"Type":"json-file","Config":map[string]string{"max-size":logSize,"max-file":"2"}},
		},
	}
}

//стейт серва
//че с ним щас
func (r *Runner) State(ctx context.Context, id string)(servers.State,error){
	var seen struct{State struct{Status string;ExitCode int;StartedAt time.Time}}
	if err := known(r.docker.ask(ctx,"GET",container(id)+"/json",nil,&seen));err != nil{return "",err}
	if seen.State.Status == "created"{return servers.Stopped,nil}
	up := seen.State.Status == "running"
	if up{if _,err := r.connect(ctx,id,true); err != nil {return "",err}}

	return r.server(id).state(up,seen.State.ExitCode,time.Since(seen.State.StartedAt)),nil
}

//готовлю контейнер
func (r *Runner) Create(ctx context.Context,id string,port int,spec servers.Spec) error{
	if err := spec.Validate(); err != nil{return err}
	if err := r.fresh().Allow(spec); err != nil{return err}

	r.mu.Lock()
	defer r.mu.Unlock()

	state,err := r.State(ctx,id)
	if err != nil && !errors.Is(err,servers.ErrNotFound){return err}
	if err == nil && !down(state){return nil}


	if err := r.remove(ctx,container(id)); err != nil{return err}
	if err := r.remove(ctx,network(id)); err != nil{return err}
	if err := r.folders.MkdirAll(id,0o755); err != nil{return err}
	if err := r.docker.ask(ctx,"POST","/networks/create",map[string]any{"Name":prefix+id},nil); err != nil{return err}
	if err := r.make(ctx,id,r.box(id,port,spec)); err != nil{return err}

	return r.giveFolder(ctx,id,filepath.Base(workDir))
}

//папку отдаю майну
func (r *Runner) giveFolder(ctx context.Context, id,folder string) error{
	var archive bytes.Buffer
	w := tar.NewWriter(&archive)
	err := w.WriteHeader(&tar.Header{Name:folder+"/",Typeflag:tar.TypeDir,Mode:0o755,Uid:player,Gid:player})
	if err := errors.Join(err,w.Close()); err != nil{return err}

	return r.docker.send(ctx,"PUT",container(id)+"/archive?path="+dataDir,&archive,nil)
}

//удаление
//конт сразу, а папка в корзину
func (r *Runner) Delete(ctx context.Context,id string) error{
	if err := r.remove(ctx,container(id)); err != nil{return err}
	if err := r.remove(ctx,network(id)); err != nil{return err}
	r.server(id).hang(nil)
	r.servers.Delete(id)
	if err := r.folders.MkdirAll(trash,0o755); err != nil{return err}
	err := r.folders.Rename(id,filepath.Join(trash,time.Now().Format(time.DateOnly)+"_"+id))
	if errors.Is(err,os.ErrNotExist){return nil}//если уже 

	return err
}

//кто отлежал свои 7 дней
func (r *Runner) expired(folder string)([]string,error){
	list,err := fs.ReadDir(r.folders.FS(),folder)
	if errors.Is(err,os.ErrNotExist){return nil,nil}
	if err != nil{return nil,err}

	var names []string
	for _,entry := range list{
		day,_,_ := strings.Cut(entry.Name(),"_")
		thrown,err := time.Parse(time.DateOnly,day)
		if err == nil && time.Since(thrown) >= keepTrash{names = append(names,entry.Name())}
	}
	return names,nil
}

//чищу корзинку с сервами
//потом корзинку у каждого серва
func (r *Runner) emptyTrash(ctx context.Context) error{
	names,err := r.expired(trash)
	if err != nil{return err}
	for _,name := range names{if err := r.wipe(ctx,filepath.Join(trash,name)); err != nil{return err}}

	list,err := fs.ReadDir(r.folders.FS(),".")
	if err != nil{return err}
	for _,folder := range list{
		id := folder.Name()
		names,err := r.expired(filepath.Join(id,trash))
		if err != nil{return err}
		//Я ЗНАЮ ЧТО НЕ ОЧЕНЬ И СТРАШНО, НО ОН ВИДИТ ТОЛЬКО СВОЕ
		//ДАЙ БОГ ВСЕ БУДЕТ ХОРОШО
		for _,name := range names{if err := r.sweep(ctx,id,"rm","-rf",filepath.Join(dataDir,trash,name)); err != nil{return err}}
	}
	return nil
}

//вайпаю папку
func (r *Runner) wipe(ctx context.Context,folder string) error{
	if err := r.sweep(ctx,folder,"find",dataDir,"-mindepth","2","-delete"); err != nil{return err}
	return r.folders.RemoveAll(folder)
}

//уборщик
//делает одну команду в папке серва
func (r *Runner) sweep(ctx context.Context,folder string,command ...string) error{
	r.sweeping.Lock()
	defer r.sweeping.Unlock()
	box := map[string]any{
		"Image":r.javaImage(sweeperJava),
		"Entrypoint":command,
		"User":fmt.Sprintf("%d:%d",player,player),
		"HostConfig":map[string]any{
			"NetworkMode":"none",
			"CapDrop":[]string{"ALL"},
			"ReadonlyRootfs":true,
			"Mounts":r.mounts(folder),
		},
	}
	if err := r.remove(ctx,container(sweeper)+"?force=1"); err != nil{return err}
	if err := r.make(ctx,sweeper,box); err != nil{return err}
	if err := r.docker.ask(ctx,"POST",container(sweeper)+"/start",nil,nil); err != nil{return err}
	var end struct{StatusCode int}
	if err := r.docker.ask(ctx,"POST",container(sweeper)+"/wait",nil,&end); err != nil{return err}
	if end.StatusCode != 0{return fmt.Errorf("уборка %s: код %d",folder,end.StatusCode)}

	return r.docker.ask(ctx,"DELETE",container(sweeper),nil,nil)
}

//делаю контейнер
//если образа нету то сам скачаю
func (r *Runner) make(ctx context.Context,id string,box map[string]any) error{
	err := r.docker.ask(ctx,"POST","/containers/create?name="+prefix+id,box,nil)
	if !errors.Is(err,errMissing){return err}

	image := box["Image"].(string)
	if _,busy := r.pulling.LoadOrStore(image,true); !busy{go r.pull(context.WithoutCancel(ctx),image)}

	return fmt.Errorf("образ %s еще качается",image)
}

//качаю образ, это долго
func (r *Runner) pull(ctx context.Context,image string){
	defer r.pulling.Delete(image)
	ctx,cancel := context.WithTimeout(ctx,pullTime)
	defer cancel()

	r.logger.Info("качаю образ","image",image)
	if err := r.docker.pull(ctx,image); err != nil{r.logger.Error("образ не скачался","image",image,"error",err);return}
	r.logger.Info("образ скачан","image",image)
}

//вырубайся
//не вырубился = докер убьет
func (r *Runner) shutdown(ctx context.Context,id string){
	patience := time.Duration(r.fresh().StopMinutes)*r.minute
	polite,cancel := context.WithTimeout(ctx,patience)
	defer cancel()
	err := r.server(id).send(polite,"stop")
	if err == nil{err = r.docker.ask(polite,"POST",container(id)+"/wait",nil,nil)}
	if err == nil{return}

	r.logger.Warn("майн не вышел сам","server",id,"error",err)
	err = r.docker.ask(ctx,"POST",fmt.Sprintf("%s/stop?t=%.0f",container(id),patience.Seconds()),nil,nil)
	if err != nil{r.logger.Error("сервер не остановился","server",id,"error",err)}
}

//вырубаю
func (r *Runner) Stop(ctx context.Context,id string) error{
	state,err := r.State(ctx,id)
	if err != nil{return err}
	if err := r.release(id); err != nil {return err}
	if down(state) || state == servers.Stopping{return nil}

	s := r.server(id)
	s.mu.Lock()
	s.stopping = true
	s.mu.Unlock()
	go r.shutdown(context.WithoutCancel(ctx),id)

	return nil
}

//удаляю в докере
func (r *Runner) remove(ctx context.Context,path string) error{
	err := r.docker.ask(ctx,"DELETE",path,nil,nil)
	if errors.Is(err,errMissing){return nil}

	return err
}

//заглядывает в корзинку
//есть что то то клинит
func (r *Runner) Clean(ctx context.Context){
	tick := time.NewTicker(cleanEvery)
	defer tick.Stop()

	for{
		if err := r.emptyTrash(ctx); err != nil{r.logger.Warn("корзинка не чистится","error",err)}

		select{
			case <-tick.C:
			case <- ctx.Done():
				return
		}
	}
}