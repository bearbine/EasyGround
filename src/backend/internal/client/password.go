package client

import(
	"context"
	"errors"
	"net/http"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/auth"	
)

//беру запирашку у панели
func(c *Client) PasswordKey(ctx context.Context)([]byte,error){
	var got struct{Key []byte `json:"key"`}
	err := c.send(ctx,http.MethodGet,"/api/key","",nil,&got)

	return got.Key,err
}
//спецом разделил на траст и пассворд кеи, потому что если бы
//ключ запоминался сразу же то можно было бы
//подсунуть свой ключ

//этой запирашке верю
func (c *Client) TrustKey(key []byte){c.passwordKey = key}

//запираю пароль
//с другого девайса не откроется
func (c *Client) seal(password string)(string,error){
	device,err := auth.DeviceHash(&c.key.PublicKey)
	if err != nil{return "",err}

	return auth.SealPassword(c.passwordKey,device,password)
}

//смена своего пароля
func (c *Client) ChangePassword(ctx context.Context,current,fresh string) error{
	sealedCurrent,errCurrent := c.seal(current)
	sealedFresh,errFresh := c.seal(fresh)
	if err := errors.Join(errCurrent,errFresh); err != nil{return err}

	return c.Do(ctx,http.MethodPost,"/api/password",map[string]string{"current_password":sealedCurrent,"new_password":sealedFresh},nil)
}

//темповый пароль юзера
//онетайм кей
func (c *Client) TempPassword(ctx context.Context,path string,fields map[string]any)(string,error){
	key,errKey := auth.OneTimeKey()
	device,errDevice := auth.DeviceHash(&c.key.PublicKey)
	if err := errors.Join(errKey,errDevice); err != nil{return "",err}

	fields["key"] = key.PublicKey().Bytes()
	var answer struct{Password string `json:"password"`}
	if err := c.Do(ctx,http.MethodPost,path,fields,&answer); err != nil{return "",err}

	return auth.OpenPassword(key,device,answer.Password)
}
