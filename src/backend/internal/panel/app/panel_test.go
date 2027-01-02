package app

import (
	"cmp"
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bearbine/EasyGround/src/backend/internal/agent/connection"
	"github.com/bearbine/EasyGround/src/backend/internal/agent/link"
	"github.com/bearbine/EasyGround/src/backend/internal/client"
	"github.com/bearbine/EasyGround/src/backend/internal/keeper"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/audit"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/auth"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/config"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/servers/fake"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/storage/postgres"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/users"
	"github.com/bearbine/EasyGround/src/backend/internal/proxy"
	"github.com/bearbine/EasyGround/src/backend/internal/socket"
	"github.com/jackc/pgx/v5/pgxpool"
)

const(
	panelUser = "panel-test"
	panelPassword = "only-for-panel-test"
	panelNewcomer = "panel-newcomer"
)
func openPanelDB(t *testing.T,envName string) *pgxpool.Pool{
	t.Helper()
	url := os.Getenv(envName)
	if url == "" && os.Getenv("CI") == "true"{t.Fatalf("нету %s",envName)}
	if url == ""{t.Skipf("нету %s",envName)}

	pool,err := postgres.Open(t.Context(),url,nil)
	if err != nil{t.Fatalf("подключение к тестовой: %v",err)}
	t.Cleanup(pool.Close)

	var name string

	if err := pool.QueryRow(t.Context(),"SELECT current_database()").Scan(&name); err != nil{t.Fatalf("имя базы: %v",err)}
	if name != "easyground_test"{t.Fatalf("нужна easyground_test, а не %s",name)}
	return pool
}

//ключ киппера для раннера
var commandKey ed25519.PublicKey
//==================================

//админ для входа
func createPanelUser(t *testing.T,adminPool *pgxpool.Pool){
	t.Helper()
	hash,err := auth.HashPassword(panelPassword)
	if err != nil{t.Fatalf("хеш пароля: %v",err)}
	if _,err := postgres.NewUserStore(adminPool).Create(t.Context(),panelUser,hash,users.RoleAdmin); err != nil{t.Fatalf("создание юзера: %v",err)}

	t.Cleanup(func(){
		ctx,cancel := context.WithTimeout(context.Background(),5*time.Second)
		defer cancel()
		for _,name := range []string{panelUser,panelNewcomer}{
			for _,query := range []string{
				"DELETE FROM public.audit_log WHERE username = $1",
				"DELETE FROM public.sessions WHERE user_id = (SELECT id FROM public.users WHERE username = $1)",
				"DELETE FROM public.servers WHERE owner_id = (SELECT id FROM public.users WHERE username = $1)",
				"DELETE FROM public.hosts WHERE name = 'pc ' || $1",
				"DELETE FROM public.users WHERE username = $1",
			}{
				if _,err := adminPool.Exec(ctx,query,name); err != nil{t.Errorf("очистка: %v",err)}
			}
		}
	})
}

//раннер и линк
func startAgent(t *testing.T,agentAddr,hostID string){
	t.Helper()
	logger := slog.New(slog.DiscardHandler)
	path := filepath.Join(t.TempDir(),"link")
	runners,err := socket.Listen(path,os.Getuid(),logger)
	if err != nil{t.Fatalf("сокет линка: %v",err)}
	go func(){_ = link.Run(t.Context(),runners,agentAddr,logger)}()

	toLink := &http.Transport{DialContext:func(ctx context.Context,_,_ string)(net.Conn,error){return socket.Dial(ctx,path,os.Getuid())}}
	go connection.New("link",hostID,commandKey,fake.New(),toLink,logger).Run(t.Context())
}

//свободный порт
func freeAddr(t *testing.T) string{
	t.Helper()
	listener,err := net.Listen("tcp","127.0.0.1:0")
	if err != nil{t.Fatalf("свободный порт: %v",err)}
	defer func(){_ = listener.Close()}()

	return listener.Addr().String()
}

//запускает панель
func startPanel(t *testing.T,databaseURL string)(url,agentAddr string){
	t.Helper()
	addr,agentAddr := freeAddr(t),freeAddr(t)
	gate,door := filepath.Join(t.TempDir(),"gate"),filepath.Join(t.TempDir(),"door")
	keeperPath := startKeeper(t)
	go func(){_ = proxy.Run(t.Context(),addr,gate,slog.New(slog.DiscardHandler))}()
	go func(){_ = proxy.Run(t.Context(),agentAddr,door,slog.New(slog.DiscardHandler))}()
	
	ctx,cancel := context.WithCancel(context.Background())
	done := make(chan error,1)
	go func(){done <- Run(ctx,addr,config.Config{DatabaseURL: databaseURL, KeeperSocket: keeperPath, AuditCheckpoint: filepath.Join(t.TempDir(),"audit.checkpoint"),GateSocket: gate,DoorSocket: door},slog.New(slog.DiscardHandler))}()
	t.Cleanup(func(){
		cancel()
		select{
		case err := <-done:
			if err != nil{t.Errorf("остановка панели: %v",err)}
		case <-time.After(10*time.Second):
			t.Error("панель не остановилась")
		}
	})

	//ждем пока начнет отвечать
	for range 50{
		if response,err := http.Get("http://"+addr+"/healthz"); err == nil{
			_ = response.Body.Close()
			if response.StatusCode == http.StatusOK{return "http://"+addr,agentAddr}
		}
		time.Sleep(100*time.Millisecond)
	}
	t.Fatal("панель не запустилась")
	return "",""
}

//кипер
func startKeeper(t *testing.T) string{
	t.Helper()
	folder := t.TempDir()
	if _,err := audit.CreateKey(filepath.Join(folder,"audit.key")); err != nil{t.Fatalf("ключ: %v",err)}
	logger,path := slog.New(slog.DiscardHandler),filepath.Join(folder,"keeper")
	k,err := keeper.New(folder,logger)
	if err != nil{t.Fatalf("кипер: %v",err)}
	listener,err := socket.Listen(path,os.Getuid(),logger)
	if err != nil{t.Fatalf("сокет кипера: %v",err)}
	t.Cleanup(func(){_ = listener.Close()})
	go func(){_ = http.Serve(listener,keeper.NewHandler(k))}() //#nosec G114
	//не удалять а то сломается CI
	commandKey = k.CommandKey()

	return path
}

//запирашка в запросе
func sealPasswords(t *testing.T,key []byte,device *ecdsa.PrivateKey,body string) string{
	t.Helper()
	var fields map[string]string
	if err := json.Unmarshal([]byte(body),&fields); err != nil{t.Fatalf("разбор запроса: %v",err)}
	hash,err := auth.DeviceHash(&device.PublicKey)
	if err != nil{t.Fatalf("отпечаток: %v",err)}
	for name,value := range fields{
		if name == "username"{continue}
		if fields[name],err = auth.SealPassword(key,hash,value); err != nil{t.Fatalf("запираю %s: %v",name,err)}
	}
	text,err := json.Marshal(fields)
	if err != nil{t.Fatalf("сборка запроса: %v",err)}

	return string(text)
}


//настоящая панель с базой: вход, хост, обмен, выход
func TestPanel(t *testing.T){
	adminPool := openPanelDB(t,"TEST_DATABASE_URL")
	openPanelDB(t,"TEST_APP_DATABASE_URL")
	createPanelUser(t,adminPool)
	url,agentAddr := startPanel(t,os.Getenv("TEST_APP_DATABASE_URL"))

	//токены из последнего ответа
	var tokens struct{
		Access string `json:"access_token"`
		Refresh string `json:"refresh_token"`
	}

	//последний ответ
	var last string

	//device подписывает запросы, у вора ключ свой
	device,errDevice := ecdsa.GenerateKey(elliptic.P256(),rand.Reader)
	thief,errThief := ecdsa.GenerateKey(elliptic.P256(),rand.Reader)
	if err := errors.Join(errDevice,errThief); err != nil{t.Fatalf("ключи девайсов: %v",err)}
	
	//последняя слюна
	var proof string

	replay := false//шлем старую слюну еще раз
	hacked := ""//что доехало вместо бодички(body)
	own := device //девайс для запиравшки
	
	var lock struct{Key []byte `json:"key"`}

	//шлет запрос и сверяет статус
	send := func(step,method,path,token,body string,status int){
		t.Helper()
		if path == "/api/login" || path == "/api/password"{body = sealPasswords(t,lock.Key,own,body)}
		r,err := http.NewRequestWithContext(t.Context(),method,url+path,strings.NewReader(cmp.Or(hacked,body)))
		if err != nil{t.Fatalf("%s: %v",step,err)}
		r.Header.Set("Content-Type","application/json")
		if token != ""{r.Header.Set("Authorization","DPoP "+token)}
		if !replay{
			route,_,_ := strings.Cut(path,"?")
			proof,err = auth.SignProof(device,auth.SignedRequest{Method:method,URL:url+route,Token:token,Body:[]byte(body)},time.Now())
			if err != nil{t.Fatalf("%s: подпись: %v",step,err)}
		}
		if proof != ""{r.Header.Set("DPoP",proof)}
		response,err := http.DefaultClient.Do(r)
		if err != nil{t.Fatalf("%s: %v",step,err)}
		defer response.Body.Close()
		answer,err := io.ReadAll(response.Body)
		if err != nil{t.Fatalf("%s: %v",step,err)}
		last = string(answer)
		if response.StatusCode != status{t.Fatalf("%s: статус %d, хотя %d, ответ %s",step,response.StatusCode,status,answer)}
		if path == "/api/login" && status == 200 || path == "/api/refresh" && status == 200{
			if err := json.Unmarshal(answer,&tokens); err != nil{t.Fatalf("%s: разбор токенов: %v",step,err)}
		}
	}
	//жду пока серв станет таким
	wait := func(id,token,state string){
		for range 50{
			send("че с сервером","GET","/api/servers/"+id,token,"",200)
			if strings.Contains(last,`"state":"`+state+`"`){break}
			time.Sleep(100*time.Millisecond)
		}
	}

	send("запирашка","GET","/api/key","","",200)
	if err := json.Unmarshal([]byte(last),&lock); err != nil{t.Fatalf("разбор запирашки: %v",err)}
	send("без токена","GET","/api/hosts","","",401)
	send("чужой пароль","POST","/api/login","",`{"username":"panel-test","password":"wrong-password-123"}`,401)
	send("вход","POST","/api/login","",`{"username":"panel-test","password":"only-for-panel-test"}`,200)
	send("хосты","GET","/api/hosts",tokens.Access,"",200)
	send("юзеры","GET","/api/users",tokens.Access,"",200)
	replay = true
	send("та же слюна второй раз","GET","/api/users",tokens.Access,"",401)
	proof = ""
	send("токен без слюны","GET","/api/users",tokens.Access,"",401)
	replay = false
	device = thief//вор украл оба токена
	send("вор с коротким","GET","/api/hosts",tokens.Access,"",401)
	send("вор с длинным","POST","/api/refresh","",`{"refresh_token":"`+tokens.Refresh+`"}`,401)
	send("вор на выходе","POST","/api/logout",tokens.Access,"",401)
	send("вор с запертым паролем","POST","/api/login","",`{"username":"panel-test","password":"only-for-panel-test"}`,400)
	device = own
	send("обмен","POST","/api/refresh","",`{"refresh_token":"`+tokens.Refresh+`"}`,200)
	send("хосты после обмена","GET","/api/hosts",tokens.Access,"",200)
	hacked = `{"username":"panel-newcomer","role":"admin"}`
	send("роль подменили по дороге","POST","/api/users",tokens.Access,`{"username":"panel-newcomer","role":"user"}`,400)
	hacked = ""
	console,errNew := client.New(strings.TrimPrefix(url,"http://"))
	if errNew != nil{t.Fatalf("клиент: %v",errNew)}
	console.TrustKey(lock.Key)
	_,errLogin := console.Login(t.Context(),panelUser,panelPassword)
	temp,errTemp := console.TempPassword(t.Context(),"/api/users",map[string]any{"username":panelNewcomer,"role":"admin"})
	if err := errors.Join(errLogin,errTemp); err != nil{t.Fatalf("создание новичка: %v",err)}
	send("выход","POST","/api/logout",tokens.Access,"",204)
	send("хосты после выхода","GET","/api/hosts",tokens.Access,"",401)
	fresh := temp+"-new"
	send("вход с темповым","POST","/api/login","",`{"username":"panel-newcomer","password":"`+temp+`"}`,200)
	other := tokens.Access//первая сессия, смена должна ее закрыть
	send("второй вход","POST","/api/login","",`{"username":"panel-newcomer","password":"`+temp+`"}`,200)
	send("хосты до смены","GET","/api/hosts",tokens.Access,"",403)
	send("смена пароля","POST","/api/password",tokens.Access,`{"current_password":"`+temp+`","new_password":"`+fresh+`"}`,204)
	send("хосты после смены","GET","/api/hosts",tokens.Access,"",200)
	send("другая сессия","GET","/api/hosts",other,"",401)
	send("вход со старым паролем","POST","/api/login","",`{"username":"panel-newcomer","password":"`+temp+`"}`,401)
	send("вход с новым паролем","POST","/api/login","",`{"username":"panel-newcomer","password":"`+fresh+`"}`,200)
	newcomer := tokens.Access
	var newcomerID string
	if err := adminPool.QueryRow(t.Context(),"SELECT id FROM public.users WHERE username = $1",panelNewcomer).Scan(&newcomerID); err != nil{t.Fatalf("ID новичка: %v",err)}
	path := "/api/users/"+newcomerID
	send("админ снова","POST","/api/login","",`{"username":"panel-test","password":"only-for-panel-test"}`,200)
	admin := tokens.Access
	var made struct{ID string `json:"id"`}
	send("создание пк","POST","/api/hosts",admin,`{"name":"pc panel-newcomer"}`,201)
	if err := json.Unmarshal([]byte(last),&made); err != nil{t.Fatalf("разбор пк: %v",err)}
	hostID := made.ID
	send("ключ пк","PUT","/api/hosts/"+hostID+"/key",admin,`{"key":"`+strings.Repeat("A",43)+`="}`,204)
	startAgent(t,agentAddr,hostID)
	send("создание сервера","POST","/api/servers",admin,`{"name":"survival","owner_id":"`+strings.TrimPrefix(path,"/api/users/")+`","host_id":"`+hostID+`","jar":"paper.jar","java":21,"memory":4,"cores":2}`,201)
	if err := json.Unmarshal([]byte(last),&made); err != nil{t.Fatalf("разбор сервера: %v",err)}
	send("сервер по ID","GET","/api/servers/"+made.ID,admin,"",200)
	if want := `"name":"survival","owner":"panel-newcomer","host":"pc panel-newcomer","port":25565,`; !strings.Contains(last,want){t.Fatalf("сервер: %s, хотя есть %s",last,want)}
	hash := strings.Repeat("a",64)
	upload := "/api/servers/"+made.ID+"/upload/"+hash+"/mods/my.jar"
	wait(made.ID,admin,"stopped")
	send("залить","PUT",upload,admin,"12345",204)
	send("врубить","POST","/api/servers/"+made.ID+"/start",admin,"",202)
	wait(made.ID,admin,"starting")
	if want := `"wanted":"running","state":"starting"`; !strings.Contains(last,want){t.Fatalf("после start: %s, хотя есть %s",last,want)}
	send("залить пока грузится","PUT",upload,admin,"12345",409)
	send("команда пока грузится","POST","/api/servers/"+made.ID+"/command",admin,`{"command":"op vova"}`,409)
	send("stop в консоли","POST","/api/servers/"+made.ID+"/command",admin,`{"command":"/stop"}`,202)
	send("после stop","GET","/api/servers/"+made.ID,admin,"",200)
	if want := `"wanted":"stopped"`; !strings.Contains(last,want){t.Fatalf("stop в консоли: %s, хотя есть %s",last,want)}
	send("файлы","GET","/api/servers/"+made.ID+"/files/",admin,"",200)
	if want := `[{"name":"plugin.jar","folder":false,"size":5}]`; last != want{t.Fatalf("файлы: %q, хотя %q",last,want)}
	send("нет папки","GET","/api/servers/"+made.ID+"/files/a%20%D0%BC%3F/b",admin,"",404)
	send("папка наружу","GET","/api/servers/"+made.ID+"/files/%2e%2e%2fevil",admin,"",400)
	send("скачать","GET","/api/servers/"+made.ID+"/file/plugin.jar",admin,"",200)
	if last != "12345"{t.Fatalf("файл: %q, хотя 12345",last)}
	send("нет файла","GET","/api/servers/"+made.ID+"/file/mods",admin,"",404)
	send("файл наружу","GET","/api/servers/"+made.ID+"/file/%2e%2e%2fevil",admin,"",400)
	send("удалить","DELETE","/api/servers/"+made.ID+"/file/plugin.jar",admin,"",204)
	send("удалить чего нет","DELETE","/api/servers/"+made.ID+"/file/mods",admin,"",404)
	send("новые настройки","PUT","/api/servers/"+made.ID+"/settings",admin,`{"name":"survival","jar":"paper.jar","java":21,"memory":8,"cores":2}`,204)
	send("перезапустить","POST","/api/servers/"+made.ID+"/restart",admin,"",202)
	send("удаление пк с сервером","DELETE","/api/hosts/"+hostID,admin,"",409)
	send("отключение","POST",path+"/disable",tokens.Access,"",204)
	send("отключенный с токеном","GET","/api/hosts",newcomer,"",401)
	send("вход отключенного","POST","/api/login","",`{"username":"panel-newcomer","password":"`+fresh+`"}`,401)
	send("включение","POST",path+"/enable",tokens.Access,"",204)
	send("старый токен после включения","GET","/api/hosts",newcomer,"",401)
	send("вход после включения","POST","/api/login","",`{"username":"panel-newcomer","password":"`+fresh+`"}`,200)
	temp,errTemp = console.TempPassword(t.Context(),path+"/password",map[string]any{})
	if errTemp != nil{t.Fatalf("сброс пароля: %v",errTemp)}
	send("токен после сброса","GET","/api/hosts",tokens.Access,"",401)
	send("вход с выданным паролем","POST","/api/login","",`{"username":"panel-newcomer","password":"`+temp+`"}`,200)
	send("снова просит сменить","GET","/api/hosts",tokens.Access,"",403)
	send("аудит с темповым","GET","/api/audit",tokens.Access,"",403)
	send("аудит","GET","/api/audit?limit=5",admin,"",200)
	if want := `"event":"password_reset","success":true,"username":"panel-test","addr":"127.0.0.1","target":"panel-newcomer"}`; !strings.Contains(last,want){t.Fatalf("аудит: %s, хотя есть %s",last,want)}

	
	var stolen int//вор пробовал четыре раза, а запись одна
	if err := adminPool.QueryRow(t.Context(),"SELECT count(*) FROM public.audit_log WHERE event = 'token_stolen' AND username = $1 AND addr = '127.0.0.1'",panelUser).Scan(&stolen); err != nil{t.Fatalf("чтение краж: %v",err)}
	if stolen != 1{t.Fatalf("краж в аудите: %d, хотя 1",stolen)}

	var events string
	if err := adminPool.QueryRow(t.Context(),"SELECT string_agg(event || ' ' || target, ', ' ORDER BY id) FROM public.audit_log WHERE username = $1 AND target IS NOT NULL",panelUser).Scan(&events); err != nil{t.Fatalf("чтение аудита: %v",err)}
		want := strings.Join([]string{
		"user_create panel-newcomer",
		"host_create pc panel-newcomer",
		"host_key pc panel-newcomer",
		"server_create survival",
		"file_put survival: mods/my.jar "+hash,
		"server_start survival",
		"file_put survival: mods/my.jar "+hash,
		"server_command survival: op vova",
		"server_stop survival",
		"file_get survival: plugin.jar",
		"file_get survival: mods",
		"file_delete survival: plugin.jar",
		"file_delete survival: mods",	
		"server_settings survival: paper.jar, java 21, 4 гб, ядер 2 -> survival: paper.jar, java 21, 8 гб, ядер 2",
		"server_restart survival",
		"user_disable panel-newcomer",
		"user_enable panel-newcomer",
		"password_reset panel-newcomer",
	},", ")
	if events != want{t.Fatalf("аудит:\n%s\nхотя:\n%s",events,want)}
}

