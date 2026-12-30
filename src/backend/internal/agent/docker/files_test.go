package docker

import(
	"errors"
	"os"
	"path/filepath"
	"testing"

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