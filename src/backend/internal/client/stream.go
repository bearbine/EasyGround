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

	response,err := (&http.Client{}).Do(r)
	if err != nil{return fmt.Errorf("панель не отвечает: %w",err)}
	defer func(){_ = response.Body.Close()}()
	if response.Header.Get("WWW-Authenticate") == "DPoP"{return ErrLoginAgain}
	if response.StatusCode != http.StatusOK{
		text,_ := io.ReadAll(io.LimitReader(response.Body,maxAnswer))
		return errors.New(strings.TrimSpace(string(text)))
	}

	rows := bufio.NewScanner(response.Body)
	for rows.Scan(){
		if number,ok := strings.CutPrefix(rows.Text(),"id: "); ok{*last = number}
		if text,ok := strings.CutPrefix(rows.Text(),"data: "); ok{line(text)}
	}
	_ = rows.Err()
	return nil
}