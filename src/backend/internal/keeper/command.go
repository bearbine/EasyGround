package keeper

import(
	"crypto/ed25519"
	"errors"
	"io/fs"
	"path/filepath"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/audit"
	"github.com/bearbine/EasyGround/src/backend/internal/protocol"
)

//проверка команды
func (k *Keeper) CommandKey() ed25519.PublicKey{return k.command.Public().(ed25519.PublicKey)}

//=======================

//ключ для команд
//если нету = новый будет
func loadCommandKey(folder string)(ed25519.PrivateKey,error){
	path := filepath.Join(folder,"command.key")
	seed,err := audit.LoadKey(path)
	if errors.Is(err,fs.ErrNotExist){seed,err = audit.CreateKey(path)}
	if err != nil{return nil,err}

	return ed25519.NewKeyFromSeed(seed),nil
}

//подпись команды
//о том что меняет серв постоянно пишу в логи
func (k *Keeper) SignCommand(host,call string, text []byte)([]byte,error){
	var command protocol.Command
	if err := protocol.Read(text,&command); err != nil{if err := protocol.Read(text,&protocol.Handshake{}); err != nil{return nil,err}}

	switch command.Do{
	case "",protocol.State,protocol.Console,protocol.List,protocol.Get:

	default:
		k.logger.Info("подписал команду","do",command.Do,"server",command.Server,"host",host)
	}

	return ed25519.Sign(k.command,protocol.TextToSign(host,call,text)),nil
}