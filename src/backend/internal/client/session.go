package client

import(
	"context"
	"net/http"
	"time"
)

//что панель отдает при входе и обмене
type tokens struct{
	Access string `json:"access_token"`
	Refresh string `json:"refresh_token"`
	ExpiresIn int `json:"expires_in"`
	MustChangePassword bool `json:"must_change_password"`
}

//======================================

//вход
//true то пароль надо менять это темп
func (c *Client) Login(ctx context.Context,username,password string)(bool,error){
	var got tokens
	sealed,err := c.seal(password)
	if err != nil{return false,err}
	err = c.send(ctx,http.MethodPost,"/api/login","",map[string]string{"username":username,"password":sealed},&got)
	if err != nil{return false,err}
	c.save(got)

	return got.MustChangePassword,nil
}

//выход
func (c *Client) Logout(ctx context.Context) error{
	return c.send(ctx,http.MethodPost,"/api/logout",c.access,nil,nil)
}

//запрос от вошедшего
func (c *Client) Do(ctx context.Context,method,path string,body,answer any) error{
	token,err := c.token(ctx)
	if err != nil{return err}
	return c.send(ctx,method,path,token,body,answer)
}

//меняет длинный на новую пару
func (c *Client) renew(ctx context.Context) error{
	var got tokens
	if err := c.send(ctx,http.MethodPost,"/api/refresh","",map[string]string{"refresh_token":c.refresh},&got); err != nil{return err}
	c.save(got)

	return nil
}

//запоминает токены
//за 30 сек до конца = меняю
func (c *Client) save(got tokens){
	c.access,c.refresh = got.Access,got.Refresh
	c.renewAt = time.Now().Add(time.Duration(got.ExpiresIn)*time.Second-30*time.Second)
}

//короткий
func (c *Client) token(ctx context.Context)(string,error){
	c.mu.Lock()
	defer c.mu.Unlock()

	if time.Now().After(c.renewAt){if err := c.renew(ctx); err != nil{return "",err}}

	return c.access,nil
}