package keeper

import(
	"crypto/hpke"
	"errors"
	"io/fs"
	"path/filepath"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/audit"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/auth"	
)

//запиралька
func (k *Keeper) PasswordKey() []byte{return k.password.PublicKey().Bytes()}
//открывашка
func (k *Keeper) OpenPassword(device []byte,sealed string)(string,error){return auth.OpenPassword(k.password,device,sealed)}
//======================================

//ключ для паролей
//нету то новый
func loadPasswordKey(folder string)(hpke.PrivateKey,error){
	path := filepath.Join(folder,"password.key")
	secret,err := audit.LoadKey(path)
	if errors.Is(err,fs.ErrNotExist){secret,err = audit.CreateKey(path)}
	if err != nil{return nil,err}

	return auth.PasswordKey(secret)
}
