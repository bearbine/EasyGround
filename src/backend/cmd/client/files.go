package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/bearbine/EasyGround/src/backend/internal/client"
)

//файл серва
type file struct{
	Name string `json:"name"`
	Folder bool `json:"folder"`
	Size int64 `json:"size"` //байт
}

//===============================================

//че в папке
func getFiles(ctx context.Context,panel *client.Client, id,folder string)([]file,error){
	address := url.URL{Path:"/api/servers/"+id+"/files"+folder}
	var files []file
	err := panel.Do(ctx,http.MethodGet,address.EscapedPath(),nil,&files)

	return files,err
}

//ls
func showFiles(ctx context.Context,panel *client.Client, id,folder string) error{
	files,err := getFiles(ctx,panel,id,folder)
	if err != nil{return err}

	var folders,others [][]string
	for _,f := range files{
		if f.Folder{folders = append(folders,[]string{f.Name+"/"});continue}
		size := fmt.Sprintf("%8.0f кб",math.Ceil(float64(f.Size)/1024))
		others = append(others,[]string{f.Name,size})
	}
	return table(append(folders,others...))
}

//файлы сервера
func filesMode(ctx context.Context,panel *client.Client, input *bufio.Scanner, id string) error{
	folder := "/" //папка серва
	for{
			fmt.Print(folder+"> ")
			if !input.Scan(){fmt.Println();return nil} //Ctrl+D
			word,name,_ := strings.Cut(strings.TrimSpace(input.Text())," ")
			full := path.Join(folder,name)
			if path.IsAbs(name){full = path.Clean(name)}

			var err error
			switch word{

			case "ls":
				err = showFiles(ctx,panel,id,folder)
			case "cd":
				if _,err = getFiles(ctx,panel,id,full); err == nil{folder = full}
			case "get":
				if name != ""{err = saveFolder(ctx,panel,id,full,path.Base(full))}
			case "put":
				if name != ""{err = sendFolder(ctx,panel,id,folder,name)}
			case "delete":
				if name != ""{err = deleteFile(ctx,panel,id,full)}
		}
		if errors.Is(err,client.ErrLoginAgain){return err}
		if err != nil {fmt.Println("ошибка:",err)}
	}
}

//  easyground/downloads
func openDownloads()(*os.Root,error){
	home,err := os.UserHomeDir()
	if err != nil{return nil,err}
	folder := filepath.Join(home,"easyground","downloads")
	if err := os.MkdirAll(folder,0o700); err != nil {return nil,err}

	return os.OpenRoot(folder)
}

//скачать файл
//пока качаю он .part
func saveFile(ctx context.Context,panel *client.Client, id,file,name string) error{
	downloads,err := openDownloads()
	if err != nil{return err}
	defer func(){_ = downloads.Close()}()
	if _,err := downloads.Lstat(name); err == nil{return fmt.Errorf("%s уже есть в %s",name,downloads.Name())}
	part,err := downloads.Create(name+".part")
	if err != nil{return err}

	address := url.URL{Path:"/api/servers/"+id+"/file"+file}
	size,err := panel.Download(ctx,address.EscapedPath(),part)
	err = errors.Join(err,part.Close())
	if err != nil{return errors.Join(err,downloads.Remove(name+".part"))}
	if err := downloads.Rename(name+".part",name); err != nil{return err}
	fmt.Printf("скачал %.0f кб в %s\n",math.Ceil(float64(size)/1024),filepath.Join(downloads.Name(),name))

	return nil
}

//скачаю фолдер
///пока качаю он .part
func saveFolder(ctx context.Context, panel *client.Client, id,from,to string) error{
	files,err := getFiles(ctx,panel,id,from)
	if err != nil{return saveFile(ctx,panel,id,from,to)} //не папка а файл
	
	downloads,err := openDownloads()
	if err != nil{return err}
	defer func(){_ = downloads.Close()}()
	if _,err := downloads.Lstat(to); err == nil{return fmt.Errorf("%s уже есть в %s",to,downloads.Name())}
	if err := downloads.Mkdir(to,0o700); err != nil {return err}

	for _,f := range files{
		save := saveFile
		if f.Folder{save = saveFolder}
		err := save(ctx,panel,id,path.Join(from,f.Name),filepath.Join(to,f.Name))
		if err != nil {return errors.Join(err,downloads.RemoveAll(to))}
	}
	
	return nil
}

//залить файл
//сверяю хеш, потом файл
func sendFile(ctx context.Context,panel *client.Client,id,folder,name string) error{
	file,err := os.Open(name) //#nosec G304
	if err != nil{return err}
	defer func(){_ = file.Close()}()

	sum := sha256.New()
	size,err := io.Copy(sum,file)
	if err != nil{return err}
	if _,err := file.Seek(0,io.SeekStart); err != nil{return err}

	full := path.Join(folder,filepath.Base(name))
	address := url.URL{Path:"/api/servers/"+id+"/upload/"+hex.EncodeToString(sum.Sum(nil))+full}
	if err := panel.Upload(ctx,address.EscapedPath(),file,size); err != nil{return err}
	fmt.Printf("залил %.0f кб в %s\n",math.Ceil(float64(size)/1024),full)

	return nil
}

//файл или папку в корзину
func deleteFile(ctx context.Context,panel *client.Client,id,file string) error{
	address := url.URL{Path:"/api/servers/"+id+"/file"+file}
	return panel.Do(ctx,http.MethodDelete,address.EscapedPath(),nil,nil)
}

//папка с пк, файл за файлом
func sendFolder(ctx context.Context, panel *client.Client, id,folder,name string) error{
	home,err := os.UserHomeDir()
	if err != nil {return err}
	if rest,ok := strings.CutPrefix(name,"~/"); ok{name = filepath.Join(home,rest)}
	name = filepath.Clean(name)

	return filepath.WalkDir(name,func(file string,entry fs.DirEntry, err error) error{
		if err != nil || entry.IsDir(){return err}
		inside,err := filepath.Rel(filepath.Dir(name),filepath.Dir(file))
		if err != nil{return err}

		return sendFile(ctx,panel,id,path.Join(folder,inside),file)
	})
}


