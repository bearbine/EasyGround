package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/bearbine/EasyGround/src/backend/internal/client"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/auth"
)

//та ли это панель
//спрашиваю первый раз
//потом помню
func checkPanel(ctx context.Context, panel *client.Client, input *bufio.Scanner,addr string) error{
	key,err := panel.PasswordKey(ctx)
	if err != nil{return err}
	config,err := os.UserConfigDir()
	if err != nil{return err}
	
	folder := filepath.Join(config,"easyground","panels")
	path := filepath.Join(folder,strings.ReplaceAll(addr,":","_"))

	saved,err := os.ReadFile(path) //#nosec G304
	if err != nil && !errors.Is(err,fs.ErrNotExist){return err}
	if err == nil && !bytes.Equal(saved,key){return fmt.Errorf("КЛЮЧ ПАНЕЛИ ДРУГОЙ, пароль не вводи! если кипер завел новый ключ, удали %s",path)}
	if err != nil{
		fmt.Println("первый раз на этой панели, сверь отпечаток с окном кипера:")
		fmt.Println(auth.Fingerprint(key))
		words,_ := ask(input,"совпадает? да/нет: ")
		if len(words) != 1 || words[0] != "да"{return errors.New("отпечаток не подтвержден")}
		if err := errors.Join(os.MkdirAll(folder,0o700),os.WriteFile(path,key,0o600)); err != nil{return err}
	}
	panel.TrustKey(key)

	return nil
}