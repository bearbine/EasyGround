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
			if !input.Scan(){return nil}
			word,name,_ := strings.Cut(strings.TrimSpace(input.Text())," ")

			var err error
			switch word{

			case "":
			case "/exit":
				return nil
			case "ls":
				err = showFiles(ctx,panel,id,folder)
			case "cd":
				next := path.Join(folder,name)
				if path.IsAbs(name){next = path.Clean(name)}
				if _,err = getFiles(ctx,panel,id,next); err == nil{folder = next}
			default:
				err = errors.New("тут есть ls, cd и /exit")

		}
		if errors.Is(err,client.ErrLoginAgain){return err}
		if err != nil {fmt.Println("ошибка:",err)}
	}
}