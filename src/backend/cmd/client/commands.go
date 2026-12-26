package main

import(
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/bearbine/EasyGround/src/backend/internal/client"
)

const help = `
hosts   список хостов
exit    выйти
`

var errUsage = errors.New("не так, набери help")

//========================================

//выполняет одну команду
func command(ctx context.Context,panel *client.Client,words []string) error{
	switch words[0]{
	case "help":
		fmt.Print(help)
		return nil
	case "hosts":
		return showHosts(ctx,panel)
	}
	return errUsage
}

//печатает таблицу
func table(rows [][]string) error{
	w := tabwriter.NewWriter(os.Stdout,0,0,2,' ',0)
	for _,row := range rows{fmt.Fprintln(w,strings.Join(row,"\t"))}
	return w.Flush()
}

//время
func date(t time.Time) string{return t.Local().Format("2006-01-02 15:04:05")}

//хосты
func showHosts(ctx context.Context,panel *client.Client) error{
	var hosts []struct{
		ID string `json:"id"`
		Name string `json:"name"`
		CreatedAt time.Time `json:"created_at"`
	}
	if err := panel.Do(ctx,http.MethodGet,"/api/hosts",nil,&hosts); err != nil{return err}

	rows := [][]string{{"ID","НАЗВАНИЕ","СОЗДАН"}}
	for _,host := range hosts{rows = append(rows,[]string{host.ID,host.Name,date(host.CreatedAt)})}
	return table(rows)
}