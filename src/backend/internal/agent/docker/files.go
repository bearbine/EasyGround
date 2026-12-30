package docker

import(
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"net/url"
	"archive/tar"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/servers"	
)

//============================================

//папка одного серва
func (r *Runner) home(id string)(*os.Root,error){
	home,err := r.folders.OpenRoot(filepath.Join(id,filepath.Base(workDir)))
	if errors.Is(err,os.ErrNotExist) {return nil,fmt.Errorf("%w: %w",servers.ErrNotFound,err)}

	return home,err
}

//ls
func (r *Runner) List(_ context.Context, id,path string)([]servers.File,error){
	home,err := r.home(id)
	if err != nil {return nil,err}
	defer func(){_ = home.Close()}()

	list,err := fs.ReadDir(home.FS(),path)
	if err != nil {return nil,fmt.Errorf("%w: %w",servers.ErrNoFolder,err)}

	files := make([]servers.File,0,len(list))
	for _,entry := range list{
		info,err := entry.Info()
		if err != nil{continue}
		files = append(files,servers.File{Name:entry.Name(),Folder:entry.IsDir(),Size:info.Size()})
	}
	return files,nil
}

//скачать файл
//через докер некоторые файлы может не прочитать
//ДОКЕР шлет TAR, в нем ОДИН файл
func (r *Runner) Get(ctx context.Context, id,path string)(servers.Content,error){
	body,err := r.docker.stream(ctx,container(id)+"/archive?path="+url.QueryEscape(workDir+"/"+path))
	if errors.Is(err,errMissing){return servers.Content{},servers.ErrNoFile}
	if err != nil{return servers.Content{},err}
	archive := tar.NewReader(body)
	file,err := archive.Next()
	if err != nil || file.Typeflag != tar.TypeReg{
		_ = body.Close()
		return servers.Content{},errors.Join(servers.ErrNoFile,err)
	}

	return servers.Content{Reader:archive,Closer:body,Size:file.Size},nil
}