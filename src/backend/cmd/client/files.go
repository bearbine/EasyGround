package main

import(
	"bufio"
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"path"
	"strings"
	"os"
	"path/filepath"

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
				err = saveFile(ctx,panel,id,full)
		}
		if errors.Is(err,client.ErrLoginAgain){return err}
		if err != nil {fmt.Println("ошибка:",err)}
	}
}

//скачать файл
// /easyground/downloads
//пока качаю он .part
func saveFile(ctx context.Context,panel *client.Client, id,file string) error{
	home,err := os.UserHomeDir()
	if err != nil{return err}
	folder := filepath.Join(home,"easyground","downloads")
	if err := os.MkdirAll(folder,0o700); err != nil{return err}
	downloads,err := os.OpenRoot(folder)
	if err != nil{return err}
	defer func(){_ = downloads.Close()}()

	name := path.Base(file)
	if _,err := downloads.Lstat(name); err == nil{return fmt.Errorf("%s уже есть в %s",name,folder)}
	part,err := downloads.Create(name+".part")
	if err != nil{return err}

	address := url.URL{Path:"/api/servers/"+id+"/file"+file}
	size,err := panel.Download(ctx,address.EscapedPath(),part)
	err = errors.Join(err,part.Close())
	if err != nil{return errors.Join(err,downloads.Remove(name+".part"))}
	if err := downloads.Rename(name+".part",name); err != nil{return err}
	fmt.Printf("скачал %.0f кб в %s\n",math.Ceil(float64(size)/1024),filepath.Join(folder,name))

	return nil
}