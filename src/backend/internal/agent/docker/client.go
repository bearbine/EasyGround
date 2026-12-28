package docker

import(
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	json "encoding/json/v2"

	"github.com/bearbine/EasyGround/src/backend/internal/socket"	
)

const(
	api = "http://docker/v1.48" //докер
	maxAnswer = 1<<20 //мб
)

var errMissing = errors.New("в докере такого нет")

//докер через сокет
type client struct{http *http.Client}

//==============================================

//новый клиент
func newClient(path string,uid int) *client{
	dial  := func(ctx context.Context,_,_ string)(net.Conn,error){return socket.Dial(ctx,path,uid)}

	return &client{&http.Client{Transport: &http.Transport{DialContext: dial}}}
}

//докер пж
func (c *client) ask(ctx context.Context, method, path string, question, answer any) error{
	var body bytes.Buffer
	if question != nil {if err := json.MarshalWrite(&body,question); err != nil{return err}}

	return c.send(ctx,method,path,&body,answer)
}

//шлю и читаю ответ
func (c *client) send(ctx context.Context, method,path string, body io.Reader,answer any) error{
	r,err := http.NewRequestWithContext(ctx,method,api+path,body)
	if err != nil{return err}
	r.Header.Set("Content-Type","application/json")
	response,err := c.http.Do(r)
	if err != nil{return err}
	defer func(){_ = response.Body.Close()}()

	text,err := io.ReadAll(io.LimitReader(response.Body,maxAnswer))
	if err != nil{return err}
	if response.StatusCode == http.StatusNotFound{return fmt.Errorf("%w: %s",errMissing,strings.TrimSpace(string(text)))}
	if response.StatusCode >= http.StatusBadRequest{return fmt.Errorf("докер отказал: %s", strings.TrimSpace(string(text)))}
	if answer == nil{return nil}

	return json.Unmarshal(text,answer)
}