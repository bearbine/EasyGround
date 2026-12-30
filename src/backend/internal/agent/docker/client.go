package docker

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	
	"github.com/bearbine/EasyGround/src/backend/internal/socket"
)

const(
	api = "http://docker/v1.48" //докер
	maxAnswer = 1<<20 //мб
)

var errMissing = errors.New("в докере такого нет")

//докер через сокет
type client struct{http *http.Client}

//докер отказал
func refused(status int,text []byte) error{
	why := strings.TrimSpace(string(text))
	if status == http.StatusNotFound{return fmt.Errorf("%w: %s",errMissing,why)}

	return fmt.Errorf("докер отказал: %s",why)
}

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
	if response.StatusCode >= http.StatusBadRequest{return refused(response.StatusCode,text)}
	if answer == nil{return nil}

	return json.Unmarshal(text,answer)
}

//качаю образ
func (c *client) pull(ctx context.Context,image string) error{
	r,err := http.NewRequestWithContext(ctx,"POST",api+"/images/create?fromImage="+url.QueryEscape(image),nil)
	if err != nil{return err}
	response,err := c.http.Do(r)
	if err != nil{return err}
	defer func(){_ = response.Body.Close()}()

	rows := jsontext.NewDecoder(response.Body)
	for{
		var row struct{
			Error string `json:"error"`
			Message string `json:"message"`
		}
		err := json.UnmarshalDecode(rows,&row)
		if errors.Is(err,io.EOF){return nil}//докачал
		if err != nil{return err}
		if trouble := row.Error+row.Message; trouble != ""{return errors.New(trouble)}
	}
}

//провод в обе стороны
func (c *client) attach(ctx context.Context, path string, old bool)(io.ReadWriteCloser,error){
	r,err := http.NewRequestWithContext(ctx,"POST",fmt.Sprintf("%s%s/attach?stream=1&stdin=1&stdout=1&stderr=1&logs=%t",api,path,old),nil)
	if err != nil{return nil,err}
	r.Header.Set("Connection","Upgrade")
	r.Header.Set("Upgrade","tcp")
	response,err := c.http.Do(r)
	if err != nil{return nil,err}
	if wire,ok := response.Body.(io.ReadWriteCloser); ok && response.StatusCode == http.StatusSwitchingProtocols{return wire,nil}

	defer func(){ _ = response.Body.Close()}()
	text,err := io.ReadAll(io.LimitReader(response.Body,maxAnswer))
	if err != nil{return nil,err}

	return nil,refused(response.StatusCode,text)
}

//даю поток от докера
//прочитал = закрой(УТОЧНЕНИЕ: ПОТОК, НЕ СЕБЯ) 
//такой мини мем, смешно же?
func (c *client) stream(ctx context.Context,path string)(io.ReadCloser,error){
	r,err := http.NewRequestWithContext(ctx,"GET",api+path,nil)
	if err != nil {return nil,err}
	response,err := c.http.Do(r)
	if err != nil {return nil,err}
	if response.StatusCode == http.StatusOK {return response.Body,nil}

	defer func(){_ = response.Body.Close()}()
	text,err := io.ReadAll(io.LimitReader(response.Body,maxAnswer))
	if err != nil{return nil,err}

	return nil,refused(response.StatusCode,text)
}