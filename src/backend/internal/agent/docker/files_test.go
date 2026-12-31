package docker

import(
	"errors"
	"os"
	"path/filepath"
	"testing"
	"io"
	"net"
	"net/http"
	"archive/tar"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"strings"
	"time"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/servers"	
)

//проверка лса
//пллагин подложил ссылку наружу
func TestList(t *testing.T){
	folder := t.TempDir()
	mine,other := filepath.Join(folder,"1","server"),filepath.Join(folder,"2","server")
	root,err := os.OpenRoot(folder)
	err = errors.Join(err,os.MkdirAll(filepath.Join(mine,"mods"),0o755),os.MkdirAll(other,0o755),
		os.WriteFile(filepath.Join(mine,"mods","my.jar"),[]byte("12345"),0o644),
		os.WriteFile(filepath.Join(other,"secret"),nil,0o644),
		os.Symlink("../../2/server",filepath.Join(mine,"neighbour")),
		os.Symlink("..",filepath.Join(mine,"up")),
		os.Symlink("/etc",filepath.Join(mine,"etc")),
	)
	if err != nil{t.Fatalf("папки: %v",err)}
	t.Cleanup(func(){_ = root.Close()})
	r := &Runner{folders:root}

	files,err := r.List(t.Context(),"1","mods")
	if want := (servers.File{Name:"my.jar",Size:5}); err != nil || len(files) != 1 || files[0] != want{t.Errorf("mods: %v %v, хотя %v",files,err,want)}
	for _,path := range []string{"neighbour","up","etc","..","../../2/server","/etc","нету","mods/my.jar"}{
		if files,err := r.List(t.Context(),"1",path); !errors.Is(err,servers.ErrNoFolder){t.Errorf("%s: %v %v, хотя ErrNoFolder",path,files,err)}
	}
	if _,err := r.List(t.Context(),"3","."); !errors.Is(err,servers.ErrNotFound){t.Errorf("нет серва: %v, хотя ErrNotFound",err)}
}

//проверка гета
//ссылка папка труба от плагина = отказ
func TestGet(t *testing.T){
	path := filepath.Join(t.TempDir(),"d.sock")
	listener,err := net.Listen("unix",path)
	if err != nil{t.Fatalf("сокет: %v",err)}
	kinds := map[string]byte{
		"/data/server/a b#.txt":tar.TypeReg, //файл
		"/data/server/link":tar.TypeSymlink, //ссылка
		"/data/server/mods":tar.TypeDir, //папка
		"/data/server/pipe":tar.TypeFifo, //труба
	}

	//вместо докера
	docker := &http.Server{Handler:http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		kind,ok := kinds[r.URL.Query().Get("path")]
		if !ok{http.Error(w,"нет",http.StatusNotFound);return}
		text := ""
		if kind == tar.TypeReg{text = "12345"}
		out := tar.NewWriter(w)
		_ = out.WriteHeader(&tar.Header{Name:"x",Typeflag:kind,Size:int64(len(text))})
		_,_ = io.WriteString(out,text)
		_ = out.Close()
	})}
	go func(){_ = docker.Serve(listener)}()
	t.Cleanup(func(){_ = docker.Close()})
	r := &Runner{docker:newClient(path,os.Getuid())}

	file,err := r.Get(t.Context(),"1","a b#.txt")
	if err != nil{t.Fatalf("файл: %v",err)}
	text,err := io.ReadAll(file)
	if err := errors.Join(err,file.Close()); err != nil || string(text) != "12345" || file.Size != 5{t.Errorf("файл: %q %d %v",text,file.Size,err)}
	for _,name := range []string{"link","mods","pipe","нету"}{
		if _,err := r.Get(t.Context(),"1",name); !errors.Is(err,servers.ErrNoFile){t.Errorf("%s: %v, хотя ErrNoFile",name,err)}
	}
}

//файлов в докер
func TestFiles(t *testing.T){
	c,ctx,folder := openDocker(t),t.Context(),t.TempDir()
	r,err := New("",0,folder,filepath.Join(t.TempDir(),"rules.json"),slog.New(slog.DiscardHandler))
	if err != nil{t.Fatalf("раннер: %v",err)}
	r.lock = func(context.Context,int) error{return nil}
	r.docker,r.command = c,func(servers.Spec) []string{return []string{"bash","-c","mkdir world; echo мир > world/level.dat; ln -s /etc etc; read -r line"}}

	const id = "00000000-0000-4000-8000-000000000002"
	t.Cleanup(func(){
		ctx := context.Background()
		_ = c.ask(ctx,"DELETE",container(id)+"?force=1",nil,nil)
		_ = r.remove(ctx,network(id))
		_ = r.wipe(ctx,id)
	})
	//=====

	//шлю text, а хеш от promised
	put := func(path,text,promised string) error{
		sum := sha256.Sum256([]byte(promised))
		return r.Put(ctx,id,path,hex.EncodeToString(sum[:]),servers.Content{Reader:strings.NewReader(text),Size:int64(len(text))})
	}
	//че лежит на диске
	check := func(path,want string){
		t.Helper()
		if text,err := os.ReadFile(filepath.Join(folder,id,"server",path)); err != nil || string(text) != want{t.Errorf("%s: %q %v, хотя %q",path,text,err,want)}
	}
	//мир уехал в корзинку, через неделю стерт
	inTrash := func(want int) string{
		t.Helper()
		list,err := os.ReadDir(filepath.Join(folder,id,trash))
		if err != nil || len(list) != want{t.Fatalf("в корзинке %d %v, хотя %d",len(list),err,want)}
		if want == 0{return ""}
		return list[0].Name()
	}

	//=====
	if err := r.Create(ctx,id,25662,servers.Spec{Jar:"a.jar",Java:21,Memory:4,Cores:2}); err != nil{t.Fatalf("создание: %v",err)}
	if err := put("a.jar","старый","старый"); err != nil{t.Fatalf("первый файл: %v",err)}
	if err := put("a.jar","злой","новый"); !errors.Is(err,servers.ErrBadFile){t.Errorf("подмена: %v, хотя ErrBadFile",err)}
	check("a.jar","старый")
	if err := put("a.jar","новый","новый"); err != nil{t.Errorf("замена: %v",err)}
	check("a.jar","новый")
	if err := put("нету/a.jar","1","1"); !errors.Is(err,servers.ErrNoFolder){t.Errorf("папки нет: %v, хотя ErrNoFolder",err)}
	if err := r.Start(ctx,id); err != nil{t.Fatalf("запуск: %v",err)}
	if err := put("a.jar","злой","злой"); !errors.Is(err,servers.ErrRunning){t.Errorf("включен: %v, хотя ErrRunning",err)}
	check("a.jar","новый")
	if err := r.DeleteFile(ctx,id,"a.jar"); !errors.Is(err,servers.ErrRunning){t.Errorf("удаление у включенного: %v, хотя ErrRunning",err)}
	r.shutdown(ctx,id) //ждет пока выйдет

	if err := put("world","1","1"); err == nil{t.Error("затер мир файлом")}
	check("world/level.dat","мир\n")
	if err := r.DeleteFile(ctx,id,"etc/passwd"); !errors.Is(err,servers.ErrNoFile){t.Errorf("вышел по ссылке: %v, хотя ErrNoFile",err)}
	if err := errors.Join(r.DeleteFile(ctx,id,"world"),r.emptyTrash(ctx)); err != nil{t.Fatalf("удаление: %v",err)}
	name := inTrash(1)
	check("../trash/"+name+"/level.dat","мир\n")
	old := time.Now().Add(-keepTrash).AddDate(0,0,-1).Format(time.DateOnly)+"_world"
	if err := errors.Join(r.sweep(ctx,id,"mv",dataDir+"/trash/"+name,dataDir+"/trash/"+old),r.emptyTrash(ctx)); err != nil{t.Fatalf("чистка: %v",err)}
	inTrash(0)
}