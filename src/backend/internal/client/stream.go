package client

import(
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

//стрим консоли
func (c *Client) Stream(ctx context.Context,path string,line func(text string)) error{
	last := ""//номер последней строки
	for{
		err := c.listen(ctx,path,&last,line)
		if ctx.Err() != nil{return nil}//сам закрыл консоль
		if err != nil{return err}//панель отказала

		select{
		case <-ctx.Done():
			return nil
		case <-time.After(time.Second):
		}
	}
}

//подключение
//nil = было открыто и кончилось
//err = не пустили
func (c *Client) listen(ctx context.Context,path string,last *string,line func(text string)) error{
	token,err := c.token(ctx)
	if err != nil{return err}
	r,err := c.request(ctx,http.MethodGet,path,token,nil)
	if err != nil{return err}
	if *last != ""{r.Header.Set("Last-Event-ID",*last)}

	body,err :=  longAnswer(r)
	if err != nil{return err}
	defer func(){_ = body.Close()}()

	rows := bufio.NewScanner(body)
	for rows.Scan(){
		if number,ok := strings.CutPrefix(rows.Text(),"id: "); ok{*last = number}
		if text,ok := strings.CutPrefix(rows.Text(),"data: "); ok{line(text)}
	}
	_ = rows.Err()
	return nil
}

//скачать файл
//если во время скачивания оборвалось
// то ошибка
func (c *Client) Download(ctx context.Context, path string, to io.Writer)(int64,error){
	token,err := c.token(ctx)
	if err != nil{return 0,err}
	r,err := c.request(ctx,http.MethodGet,path,token,nil)
	if err != nil{return 0,err}
	body,err := longAnswer(r)
	if err != nil{return 0,err}
	defer func(){_ = body.Close()}()

	size,err := io.Copy(to,body)
	if err != nil{return 0,fmt.Errorf("файл не докачан: %w",err)}

	return size,nil
}

//шлю запрос и даю ответ стримом
func longAnswer(r *http.Request)(io.ReadCloser,error){
	response,err := (&http.Client{}).Do(r)
	if err != nil{return nil,fmt.Errorf("панель не отвечает: %w",err)}
	if response.StatusCode < 300{return response.Body,nil}

	defer func(){_ = response.Body.Close()}()
	if response.Header.Get("WWW-Authenticate") == "DPoP"{return nil,ErrLoginAgain}
	text, _ := io.ReadAll(io.LimitReader(response.Body,maxAnswer))

	return nil,errors.New(strings.TrimSpace(string(text)))
}

//залить файл
func (c *Client) Upload(ctx context.Context, path string, file io.Reader, size int64) error{
	token,err := c.token(ctx)
	if err != nil{return err}
	r,err := c.request(ctx,http.MethodPut,path,token,nil)
	if err != nil{return err}

	r.Header.Set("Expect","100-continue")
	
	r.ContentLength = size
	if size > 0{r.Body = io.NopCloser(file)}
	answer,err := longAnswer(r)
	if err != nil{return err}

	return answer.Close()
}
