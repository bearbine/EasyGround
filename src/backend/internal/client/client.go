package client

import(
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"strings"
	"time"
	"sync"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/auth"
)

//больше этого не читаю
const maxAnswer = 1<<20

//сессия кончилась
//надо вход
var ErrLoginAgain = errors.New("войдите заново")

//связь с панелью
//ключ и токены живут в памяти
type Client struct{
	url string
	key *ecdsa.PrivateKey
	http *http.Client
	access string
	refresh string
	renewAt time.Time
	mu sync.Mutex 
	passwordKey []byte
}

//================================================

//новый клиент с ключом
func New(addr string)(*Client,error){
	//связь пока что без шифра, запирашка дял пароля уже есть
	addrPort,err := netip.ParseAddrPort(addr)
	if err != nil || !addrPort.Addr().IsLoopback(){return nil,fmt.Errorf("адрес %q: нужен этот пк, например 127.0.0.1:8080",addr)}
	
	key,err := ecdsa.GenerateKey(elliptic.P256(),rand.Reader)
	if err != nil{return nil,fmt.Errorf("ключ девайса: %w",err)}

	return &Client{url:"http://"+addr,key:key,http:&http.Client{Timeout:20*time.Second}},nil
}

//подпись запроса, шлет и разбор
func (c *Client) send(ctx context.Context,method,path,token string,body,answer any) error{
	var content []byte
	if body != nil{
		var err error
		if content,err = json.Marshal(body); err != nil{return fmt.Errorf("подготовка запроса: %w",err)}
	}
	r,err := c.request(ctx,method,path,token,content)
	if err != nil{return err}
	response,err := c.http.Do(r)
	if err != nil{return fmt.Errorf("панель не отвечает: %w",err)}
	defer func(){_ = response.Body.Close()}()
	text,err := io.ReadAll(io.LimitReader(response.Body,maxAnswer))
	if err != nil{return fmt.Errorf("чтение ответа: %w",err)}
	if response.Header.Get("WWW-Authenticate") == "DPoP"{return ErrLoginAgain}
	if response.StatusCode >= 300{return errors.New(strings.TrimSpace(string(text)))}
	if answer == nil{return nil}
	if err := json.Unmarshal(text,answer); err != nil{return fmt.Errorf("разбор ответа: %w",err)}

	return nil
}

//собираю запрос и подписываю слюной
func (c *Client) request(ctx context.Context, method,path,token string, content []byte)(*http.Request,error){
	r,err := http.NewRequestWithContext(ctx,method,c.url+path,bytes.NewReader(content))
	if err != nil{return nil,fmt.Errorf("подготовка запроса: %w",err)}

	route,_,_ := strings.Cut(path,"?")
	proof,err := auth.SignProof(c.key,auth.SignedRequest{Method:method,URL:c.url+route,Token:token,Body:content},time.Now())
	if err != nil{return nil,fmt.Errorf("подпись запроса: %w",err)}
	r.Header.Set("DPoP",proof)
	r.Header.Set("Content-Type","application/json")
	if token != ""{r.Header.Set("Authorization","DPoP "+token)}

	return r,nil
}