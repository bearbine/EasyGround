package keeper

import (
	"bytes"
	"context"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/audit"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/auth"
	"github.com/bearbine/EasyGround/src/backend/internal/socket"
)

//дольше кипера не жду
const answerTime = 5*time.Second

//связь с кипером
type Client struct{http *http.Client}

//запирашка
func (c *Client) PasswordKey(ctx context.Context)([]byte,error){return c.ask(ctx,"password/key",request{})}

//открывашка
func (c *Client) OpenPassword(ctx context.Context,device []byte,sealed string)(string,error){
	password,err := c.ask(ctx,"password/open",request{Device:device,Sealed:sealed})
	return string(password),err
}

//подписать новую записьь
func (c *Client) Sign(ctx context.Context,record audit.Record,prev []byte)([]byte,error){return c.ask(ctx,"audit/sign",request{Record:record,Prev:prev})}

//подписать команду раннеру
func(c *Client) SignCommand(ctx context.Context, host,call string, text []byte)([]byte,error){return c.ask(ctx,"command/sign",request{Host:host,Call:call,Text:text})}
//=============================================

//кипер в сокете
func NewClient(path string,uid int) *Client{
	dial := func(ctx context.Context, _,_ string)(net.Conn,error){return socket.Dial(ctx,path,uid)}
	return &Client{http:&http.Client{Transport:&http.Transport{DialContext: dial},Timeout: answerTime}}
}

//сходится ли старенькая зап
//чекер
func (c *Client) Check(ctx context.Context,record audit.Record, prev,mac []byte)(bool,error){
	_,err := c.ask(ctx,"audit/check",request{Record:record,Prev:prev,MAC:mac})
	if errors.Is(err,ErrNotNext){return false,nil}

	return err == nil,err
}

//просьба к киперу
//не к криперу2004
func (c *Client) ask(ctx context.Context,what string, asked request)([]byte,error){
	text,err := json.Marshal(asked)
	if err != nil{return nil,err}
	r,err := http.NewRequestWithContext(ctx,http.MethodPost,"http://keeper/"+what,bytes.NewReader(text))
	if err != nil{return nil,err}
	response,err := c.http.Do(r)
	if err != nil{return nil,fmt.Errorf("кипер не отвечает: %w",err)}
	defer func(){_ = response.Body.Close()}()

	answer,err := io.ReadAll(io.LimitReader(response.Body,maxRequest))
	if err != nil{return nil,fmt.Errorf("ответ кипера: %w",err)}
	if response.StatusCode == http.StatusConflict{return nil,ErrNotNext}
	if response.StatusCode == http.StatusUnprocessableEntity{return nil,auth.ErrSealed }
	if response.StatusCode >= http.StatusBadRequest{return nil,fmt.Errorf("кипер отказал: %s",response.Status)}

	return answer,nil
}

