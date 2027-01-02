package main

import(
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/bearbine/EasyGround/src/backend/internal/client"
	"github.com/bearbine/EasyGround/src/backend/internal/terminal"
)

//========================================

func main(){os.Exit(run())}

//ретурним код выхода
func run() int{
	addr := flag.String("addr","127.0.0.1:8080","адрес панели")
	flag.Parse()

	panel,err := client.New(*addr)
	if err != nil{fmt.Fprintln(os.Stderr,"ошибка:",err);return 2}

	ctx := context.Background()
	input := bufio.NewScanner(os.Stdin)
	if err := checkPanel(ctx,panel,input,*addr); err != nil{fmt.Fprintln(os.Stderr,"ошибка:",err);return 1}
	if err := login(ctx,panel,input); err != nil{fmt.Fprintln(os.Stderr,"ошибка:",err);return 1}

	//CTRL+D ИЛИ exit = ВЫХОД
	//CTRL+C УБИВАЕТ ПРОГУ
	for{
		words,ok := ask(input,"> ")
		if !ok || len(words) > 0 && words[0] == "exit"{break}
		if len(words) == 0{continue}

		err := command(ctx,panel,input,words)
		if errors.Is(err,client.ErrLoginAgain){
			fmt.Println("сессия кончилась, войди заново")
			err = login(ctx,panel,input)
		}
		if err != nil{fmt.Println("ошибка:",err)}
	}
	if err := panel.Logout(ctx); err != nil{fmt.Fprintln(os.Stderr,"ошибка:",err);return 1}
	fmt.Println("вышел")
	return 0
}

//читает строку и режет на слова
//false = ввод кончилса
func ask(input *bufio.Scanner,prompt string)([]string,bool){
	fmt.Print(prompt)
	if !input.Scan(){return nil,false}

	return strings.Fields(input.Text()),true	
}

//спрашивает имя и пароль, пока панель не пустит
func login(ctx context.Context,panel *client.Client,input *bufio.Scanner) error{
	for{
		words,ok := ask(input,"имя: ")
		if !ok{return errors.New("ввод закрыт")}
		password,err := terminal.ReadTerminalPassword("пароль: ")
		if err != nil{return err}

		temporary,err := panel.Login(ctx,strings.Join(words," "),password)
		if err != nil{fmt.Println("ошибка:",err);continue}
		if temporary{fmt.Println("пароль темповый, смени его: password")}
		return nil
	}
}