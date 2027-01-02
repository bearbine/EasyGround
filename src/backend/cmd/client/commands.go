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
	"strconv"
	"bufio"
	"encoding/base64"

	"github.com/bearbine/EasyGround/src/backend/internal/client"
	"github.com/bearbine/EasyGround/src/backend/internal/terminal"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/auth"
)

const help = `
хосты
  hosts                   список
  add <название>          добавить
  rename <id> <название>  переименовать
  delete <id>             удалить
  host-key <id> <ключ>    ключ пк

серверы
  servers                 список
  server-add ...          создать
  start <id>              врубить
  restart <id>            перезапустить
  stop <id>               вырубить
  settings <id>           поменять настройки
  console <id>            открыть консоль
  files <id>              файлы сервера
  server-delete <id>      удалить

юзеры
  users                   список
  user-add <имя> <роль>   создать, роль admin или user
  disable <id>            отключить
  enable <id>             включить
  reset <id>              выдать темповый пароль

прочее
  password                сменить свой пароль
  audit                   последние записи аудита
  exit                    выйти
`

var errUsage = errors.New("не так, набери help")

const(
	//Короче тут очень спорный момент как для меня
	
	//если кто-то в терминале разбирается, прошу создать пулл реквест
	//что бы пофиксить вот эту часть
	//если я все таки дойду то я поменяю сам
	lineUp = "\x1b[1A" //курсор на строку вверх
	eraseLine = "\x1b[2K" //стереть строку
)

//========================================

//выполняет одну команду
func command(ctx context.Context,panel *client.Client,input *bufio.Scanner,words []string) error{

	need := map[string]int{
		"add":1,
		"rename":2,
		"delete":1,
		"host-key":2,
		"user-add":2,
		"disable":1,
		"enable":1,
		"reset":1,
		"start":1,
		"restart":1,
		"stop":1,
		"server-delete":1,
		"console":1,
		"files":1,
		"settings":1,
	}

	if len(words) <= need[words[0]]{return errUsage}

	switch words[0]{
	case "help":
		fmt.Print(help)
		return nil
	case "hosts":
		return showHosts(ctx,panel)
	case "add":
		return panel.Do(ctx,http.MethodPost,"/api/hosts",map[string]string{"name":strings.Join(words[1:]," ")},nil)
	case "rename":
		return panel.Do(ctx,http.MethodPatch,"/api/hosts/"+words[1],map[string]string{"name":strings.Join(words[2:]," ")},nil)
	case "delete":
		return panel.Do(ctx,http.MethodDelete,"/api/hosts/"+words[1],nil,nil)
	case "host-key":
		key,err := base64.RawURLEncoding.DecodeString(words[2])
		if err != nil{return errors.New("это не ключ, он в окне раннера: answer_key")}
		return panel.Do(ctx,http.MethodPut,"/api/hosts/"+words[1]+"/key",map[string]any{"key":key},nil)	
	case "users":
		return showUsers(ctx,panel)
	case "user-add":
		return showPassword(ctx,panel,"/api/users",map[string]any{"username":words[1],"role":words[2]})
	case "reset":
		return showPassword(ctx,panel,"/api/users/"+words[1]+"/password",map[string]any{})
	case "disable","enable":
		return panel.Do(ctx,http.MethodPost,"/api/users/"+words[1]+"/"+words[0],nil,nil)
	case "password":
		return changePassword(ctx,panel)
	case "audit":
		return showAudit(ctx,panel)
	case "servers":
		return showServers(ctx,panel)
	case "server-add":
		return addServer(ctx,panel,input)
	case "start","stop","restart":
		return panel.Do(ctx,http.MethodPost,"/api/servers/"+words[1]+"/"+words[0],nil,nil)
	case "server-delete":
		return panel.Do(ctx,http.MethodDelete,"/api/servers/"+words[1],nil,nil)		
	case "console":
		return openConsole(ctx,panel,input,words[1])
	case "files":
		return filesMode(ctx,panel,bufio.NewScanner(os.Stdin),words[1]) 
	case "settings":
		return changeSettings(ctx,panel,input,words[1])	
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

//юзеры
func showUsers(ctx context.Context,panel *client.Client) error{
	var users []struct{
		ID string `json:"id"`
		Username string `json:"username"`
		Role string `json:"role"`
		DisabledAt *time.Time `json:"disabled_at"`
	}
	if err := panel.Do(ctx,http.MethodGet,"/api/users",nil,&users); err != nil{return err}

	rows := [][]string{{"ID","ИМЯ","РОЛЬ","СОСТОЯНИЕ"}}
	for _,user := range users{
		state := "работает"
		if user.DisabledAt != nil{state = "отключен"}
		rows = append(rows,[]string{user.ID,user.Username,user.Role,state})
	}
	return table(rows)
}

//новая учетка или сброс
func showPassword(ctx context.Context,panel *client.Client,path string,fields map[string]any) error{
	password,err := panel.TempPassword(ctx,path,fields)
	if err != nil{return err}

	fmt.Println("темп пароль:",password)
	return nil
}

//смена своего пароля
func changePassword(ctx context.Context,panel *client.Client) error{
	current,errCurrent := terminal.ReadTerminalPassword("текущий пароль: ")
	fresh,errFresh := terminal.ReadTerminalPassword("новый пароль: ")
	repeat,errRepeat := terminal.ReadTerminalPassword("повтори новый: ")
	if err := errors.Join(errCurrent,errFresh,errRepeat); err != nil{return err}
	if fresh != repeat{return errors.New("пароли не совпадают")}

	breached,err := auth.NewBreachChecker().IsBreached(ctx,fresh)
	if err != nil{fmt.Println("база утечек не отвечает, пароль не проверен")}
	if breached{return errors.New("этот пароль есть в утечках, выбери другой")}

	return panel.ChangePassword(ctx,current,fresh)
}

//последние 20 записей аудита
func showAudit(ctx context.Context,panel *client.Client) error{
	var entries []struct{
		CreatedAt time.Time `json:"created_at"`
		Event string `json:"event"`
		Success bool `json:"success"`
		Username string `json:"username"`
		Addr string `json:"addr"`
		Target string `json:"target"`
	}
	if err := panel.Do(ctx,http.MethodGet,"/api/audit?limit=20",nil,&entries); err != nil{return err}

	rows := [][]string{{"КОГДА","СОБЫТИЕ","ИТОГ","КТО","ОТКУДА","НАД КЕМ"}}
	for _,entry := range entries{
		result := "отказ"
		if entry.Success{result = "ок"}
		rows = append(rows,[]string{date(entry.CreatedAt),entry.Event,result,entry.Username,entry.Addr,entry.Target})
	}
	return table(rows)
}

//игровые серверы
func showServers(ctx context.Context,panel *client.Client) error{
	var servers []struct{
		ID string `json:"id"`
		Name string `json:"name"`
		Owner string `json:"owner"`
		Host string `json:"host"`
		Port int `json:"port"`
		Jar string `json:"jar"`
		Java int `json:"java"`
		Memory int `json:"memory"`
		Cores int `json:"cores"`
		Wanted string `json:"wanted"`
		State string `json:"state"`
		SeenAt *time.Time `json:"seen_at"`
		GaveUp bool `json:"gave_up"`
	}
	if err := panel.Do(ctx,http.MethodGet,"/api/servers",nil,&servers); err != nil{return err}

	rows := [][]string{{"ID","НАЗВАНИЕ","ХОЗЯИН","ПК","ПОРТ","СОСТОЯНИЕ","НАСТРОЙКИ"}}
	for _,s := range servers{
		settings := fmt.Sprintf("%s, java %d, %d гб, ядер %d",s.Jar,s.Java,s.Memory,s.Cores)
		rows = append(rows,[]string{s.ID,s.Name,s.Owner,s.Host,strconv.Itoa(s.Port),serverStatus(s.Wanted,s.State,s.GaveUp,s.SeenAt),settings})
	}
	return table(rows)
}

//новый сервер
func addServer(ctx context.Context,panel *client.Client,input *bufio.Scanner) error{
	var args []string
	for _,question := range []string{"id юзера: ","id пк: ","файл .jar: ","java (8, 17, 21, 25): ","память, гб: ","ядра: ","название: "}{
		words,ok := ask(input,question)
		if !ok{return errors.New("ввод закрыт")}
		args = append(args,strings.Join(words," "))
	}

	java,errJava := strconv.Atoi(args[3])
	memory,errMemory := strconv.Atoi(args[4])
	cores,errCores := strconv.Atoi(args[5])
	if errJava != nil || errMemory != nil || errCores != nil{return errors.New("java, память и ядра пиши числом")}

	return panel.Do(ctx,http.MethodPost,"/api/servers",map[string]any{
		"owner_id":args[0],"host_id":args[1],"jar":args[2],"java":java,"memory":memory,"cores":cores,
		"name":args[6],
	},nil)
}

//че с сервом
func serverStatus(wanted,state string,gaveUp bool,seenAt *time.Time) string{
	names := map[string]string{"stopped":"выключен","starting":"грузится","running":"работает","stopping":"выключается","crashed":"упал"}
	switch{
	case seenAt == nil:
		return "еще не смотрел"
	case time.Since(*seenAt) > 15*time.Second:
		return "нет связи, последнее: "+names[state]
	case wanted == "deleted":
		return "удаляется"
	case wanted == "restarting":
		return "перезапускается"
	case gaveUp:
		return "падает, жми start"
	}
	return names[state]
}

//живая консоль
func openConsole(ctx context.Context,panel *client.Client,input *bufio.Scanner,id string) error{
	ctx,cancel := context.WithCancel(ctx)
	defer cancel()

	//слушаю в фоне
	closed := make(chan error,1)
	go func(){
		err := panel.Stream(ctx,"/api/servers/"+id+"/console",func(text string){fmt.Println(text)})
		if err != nil{fmt.Println("консоль закрылась, нажми Enter")}
		closed <- err
	}()

	fmt.Println("консоль, выйти: /exit")
	for input.Scan(){
		command := strings.TrimSpace(input.Text())
		if command == "/exit"{break}
		select{
		case err := <-closed:
			return err
		default:
		}
		if command == ""{continue}
		fmt.Print(lineUp+eraseLine)
		if err := panel.Do(ctx,http.MethodPost,"/api/servers/"+id+"/command",map[string]string{"command":command},nil); err != nil{fmt.Println("ошибка:",err)}
	}
	cancel()
	<-closed//жду пока фон закончит

	return nil
}

//новые настройки 
func changeSettings(ctx context.Context,panel *client.Client,input *bufio.Scanner,id string) error{
	var now struct{
		Name string `json:"name"`
		Jar string `json:"jar"`
		Java int `json:"java"`
		Memory int `json:"memory"`
		Cores int `json:"cores"`
	}
	if err := panel.Do(ctx,http.MethodGet,"/api/servers/"+id,nil,&now); err != nil{return err}

	fmt.Println("Enter = оставить как есть")
	var args []string
	for _,field := range [][2]string{
		{"название",now.Name},{"файл .jar",now.Jar},{"java (8, 17, 21, 25)",strconv.Itoa(now.Java)},
		{"память, гб",strconv.Itoa(now.Memory)},{"ядра",strconv.Itoa(now.Cores)},
	}{
		words,ok := ask(input,field[0]+" ["+field[1]+"]: ")
		if !ok{return errors.New("ввод закрыт")}
		if len(words) == 0{words = []string{field[1]}}
		args = append(args,strings.Join(words," "))
	}

	java,errJava := strconv.Atoi(args[2])
	memory,errMemory := strconv.Atoi(args[3])
	cores,errCores := strconv.Atoi(args[4])
	if errJava != nil || errMemory != nil || errCores != nil{return errors.New("java, память и ядра пиши числом")}

	err := panel.Do(ctx,http.MethodPut,"/api/servers/"+id+"/settings",map[string]any{"name":args[0],"jar":args[1],"java":java,"memory":memory,"cores":cores},nil)
	if err == nil{fmt.Println("сохранил, подхватится после restart")}
	return err
}