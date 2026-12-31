package docker

import (
	"archive/tar"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"crypto/sha256"
	"encoding/hex"
	"time"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/servers"
)

//когда выкинул
//милисеки мне посоветовали как решение бага с именами
//по этому я их юзаю, вполне норм себя показали
const throwAt = "2006-01-02_15-04-05.000"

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

//распаковка в папку
func (r *Runner) unpack(ctx context.Context, id,folder string, archive io.Reader) error{

	r.mu.Lock()
	defer r.mu.Unlock()

	state,err := r.State(ctx,id)
	if err != nil{return err}
	if !down(state){return servers.ErrRunning}

	err = r.docker.send(ctx,"PUT",container(id)+"/archive?noOverwriteDirNonDir=1&path="+url.QueryEscape(workDir+"/"+folder),archive,nil)
	if errors.Is(err,errMissing){return servers.ErrNoFolder}

	return err
}

//залить файл
//во времеенный файл раннера потом серву
func (r *Runner) Put(ctx context.Context, id,path,hash string, file servers.Content) error{
	if file.Size < 0 || file.Size > servers.MaxFile{return servers.ErrBadFile}
	folder,name,err := r.existingFolder(id,path)
	if err != nil{return err}

	temp,err := os.CreateTemp(r.folders.Name(),"put")
	if err != nil {return err}
	defer func(){_ = temp.Close()}()
	if err := os.Remove(temp.Name()); err != nil {return err}

	sum := sha256.New()
	archive := tar.NewWriter(temp)
	header := tar.Header{Name:name,Mode:0o644,Uid:player,Gid:player,Size:file.Size,ModTime:time.Now()}

	for i,l := range name{
		if l != '/'{continue}
		if err := archive.WriteHeader(&tar.Header{Name:name[:i+1],Typeflag:tar.TypeDir,Mode:0o755,Uid:player,Gid:player,ModTime:time.Now()}); err != nil{return err}
	}
	if err := archive.WriteHeader(&header); err != nil{return err}
	if _,err := io.CopyN(io.MultiWriter(archive,sum),file,file.Size); err != nil{return err}
	if hex.EncodeToString(sum.Sum(nil)) != hash{return servers.ErrBadFile}
	if err := archive.Close(); err != nil{return err}
	if _,err := temp.Seek(0,io.SeekStart); err != nil{return err}

	return r.unpack(context.WithoutCancel(ctx),id,folder,temp)
}

//файл или папка 
//в корзину серва
func (r *Runner) DeleteFile(ctx context.Context, id,path string) error{
	home,err := r.home(id)
	if err != nil {return err}
	defer func(){_ = home.Close()}()
	if _,err := home.Lstat(path); err != nil {return fmt.Errorf("%w: %w",servers.ErrNoFile,err)}

	r.mu.Lock()
	defer r.mu.Unlock()
	state,err := r.State(ctx,id)
	if err != nil {return err}
	if !down(state) {return servers.ErrRunning}
	if err := r.giveFolder(ctx,id,trash); err != nil{return err}
	name := time.Now().Format(throwAt)+"_"+filepath.Base(path)

	return r.sweep(ctx,id,"mv","-T",workDir+"/"+path,filepath.Join(dataDir,trash,name))
}

//какая папка уже есть
//чего нет то создаю вместе с файлом
func (r *Runner) existingFolder(id,path string)(folder,name string,err error){
	home,err := r.home(id)
	if err != nil{return "","",err}
	defer func(){_ = home.Close()}()

	folder = filepath.Dir(path)
	for folder != "."{
		if _,err := home.Lstat(folder); !errors.Is(err,os.ErrNotExist){break}
		folder = filepath.Dir(folder)
	}
	name,err = filepath.Rel(folder,path)

	return folder,name,err
}