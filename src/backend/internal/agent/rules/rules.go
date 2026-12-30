package rules

import(
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	json "encoding/json/v2"
	"encoding/json/jsontext"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/servers"	
)

var ErrBroken = errors.New("сломаны правила")
var ErrForbidden = errors.New("правила этого не разрешают")

//правила на конкретном абоненте
type Rules struct{
	Memory int `json:"memory"` //гб на все серверы вместе
	Cores int `json:"cores"` //ядер одному серверу
	Java []int `json:"java"` //какие джавы
	Image string `json:"image"` //образ
	JavaMemory int `json:"java_memory"` //скок процентов отдаю джаве
	Processes int `json:"processes"` //скок процессов одному серверу
	StopMinutes int `json:"stop_minutes"` //скок жду пока майн выключится
}

const(
	//проценты
	minJavaMemory = 10
	maxJavaMemory = 95
	minProcesses = 100
)


//=======================================================================

//правила по дефолту
func standard() (Rules,error){
	var pc syscall.Sysinfo_t
	if err := syscall.Sysinfo(&pc); err != nil{return Rules{},err}
	memory := int(pc.Totalram*uint64(pc.Unit)>>30/2)

	return Rules{
		Memory:max(memory,servers.MinMemory),
		Cores:max(runtime.NumCPU()/2,servers.MinCores),
		Java:[]int{8,17,21,25},
		Image:"eclipse-temurin:{java}-jre",
		JavaMemory:70,
		Processes:512,
		StopMinutes:2,
	},nil
}

//создаю файл правил
func create(folder *os.Root,name string)(Rules,error){
	r,err := standard()
	if err != nil{return Rules{},err}
	text,err := json.Marshal(r,jsontext.WithIndent("\t"))
	if err != nil{return Rules{},err}

	return r,folder.WriteFile(name,text,0o600)
}

//читаю правила
func Load(path string)(Rules,error){
	if err := os.MkdirAll(filepath.Dir(path),0o700); err != nil {return Rules{},err}
	folder,err := os.OpenRoot(filepath.Dir(path))
	if err != nil {return Rules{},err}
	defer func(){_ = folder.Close()}()

	text,err := folder.ReadFile(filepath.Base(path))
	if errors.Is(err,os.ErrNotExist) {return create(folder,filepath.Base(path))}
	if err != nil {return Rules{},err}

	var r Rules
	if err := json.Unmarshal(text,&r,json.RejectUnknownMembers(true)); err != nil{return Rules{},fmt.Errorf("%w: %w",ErrBroken,err)}

	return r,r.check()
}

//проверка правил
func (r Rules) check() error{
	switch{
	case r.Memory < servers.MinMemory:
		return fmt.Errorf("%w: memory от %d",ErrBroken,servers.MinMemory)
	case r.Cores < servers.MinCores:
		return fmt.Errorf("%w: cores от %d",ErrBroken,servers.MinCores)
	case len(r.Java) == 0:
		return fmt.Errorf("%w: java пустая",ErrBroken)
	case !strings.Contains(r.Image,":") || !strings.Contains(r.Image,"{java}"):
		return fmt.Errorf("%w: image нужен как eclipse-temurin:{java}-jre",ErrBroken)
	case r.JavaMemory < minJavaMemory || r.JavaMemory > maxJavaMemory:
		return fmt.Errorf("%w: java_memory от %d до %d",ErrBroken,minJavaMemory,maxJavaMemory)
	case r.Processes < minProcesses:
		return fmt.Errorf("%w: processes от %d",ErrBroken,minProcesses)
	case r.StopMinutes < 1:
		return fmt.Errorf("%w: stop_minutes от 1",ErrBroken)
	}
	return nil
}

//разрешение
func (r Rules) Allow(spec servers.Spec) error{
	switch{
	case !slices.Contains(r.Java,spec.Java):
		return fmt.Errorf("%w: java %d, можно %v",ErrForbidden,spec.Java,r.Java)
	case spec.Cores > r.Cores:
		return fmt.Errorf("%w: ядер %d, можно до %d",ErrForbidden,spec.Cores,r.Cores)
	case spec.Memory > r.Memory:
		return fmt.Errorf("%w: памяти %d гб, можно до %d",ErrForbidden,spec.Memory,r.Memory)
	}
	return nil
}