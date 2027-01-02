package httptransport

import (
	"net/http"
	"log/slog"
	"context"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/auth"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/servers"
)

type Deps struct{
	Logger *slog.Logger//лог панели
	Hosts HostStore//сторедж хостов
	LoginChecker LoginChecker//проверка имени и пароля
	LoginJournal LoginJournal//аудит входов
	Sessions SessionStore //сесиии и токены
	Users UserStore//учетки панели
	Passwords PasswordOpener//кто открывает пароли
	Audit AuditReader//чтение аудита
	URL string//адрес панели, как его видит клиент	
	Servers ServerStore//игровые сервера
	Watcher ServerWatcher//че с серверами
	Runner func(hostID string) servers.Runner//раннер нужного пк
	Closing context.Context//кончится когда панель выключают	
}
//=======================
// NewHandler создает маршрутизатор хттп запросов панели
func NewHandler(deps Deps) http.Handler{
	mux := http.NewServeMux()
	limiter := auth.NewLoginLimiter()//тормоз общий: вход и смена пароля
	used := auth.NewUsedProofs()//юзаные слюны
	//открыто без входа
	
	mux.HandleFunc("POST /api/login",requireJSON(login(deps.LoginChecker,deps.Passwords,deps.Sessions,deps.LoginJournal,limiter,deps.Logger)))//вход и тормоз один на всю панель
	mux.HandleFunc("POST /api/refresh",requireJSON(refresh(deps.Sessions,used,deps.LoginJournal,deps.Logger)))//обмен длинного токена на новую пару
	mux.HandleFunc("POST /api/logout",logout(deps.Sessions,deps.Logger))//выход, тела у запроса нет
	mux.Handle("POST /api/password",requireLogin(deps.Sessions,deps.Logger,requireJSON(changePassword(deps.LoginChecker,deps.Passwords,deps.Users,limiter,deps.Logger))))//смена своего пароля
	mux.HandleFunc("GET /api/key",givePasswordKey(deps.Passwords,deps.Logger))//запирашка для паролей

	//это можно и обычному юзеру, видит он ток свое
	entered := func(next http.HandlerFunc) http.Handler{return requireLogin(deps.Sessions,deps.Logger,requireOwnPassword(next))}//вошел и пароль не темповый
	mux.Handle("GET /api/servers",entered(listServers(deps.Servers,deps.Watcher,deps.Logger)))//список серверов
	mux.Handle("GET /api/servers/{id}",entered(getServer(deps.Servers,deps.Watcher,deps.Logger)))//один сервер
	mux.Handle("POST /api/servers/{id}/start",entered(pressServer(deps.Servers,deps.Watcher,deps.Logger,servers.WantRunning)))//врубить
	mux.Handle("POST /api/servers/{id}/stop",entered(pressServer(deps.Servers,deps.Watcher,deps.Logger,servers.WantStopped)))//вырубить
	mux.Handle("POST /api/servers/{id}/restart",entered(pressServer(deps.Servers,deps.Watcher,deps.Logger,servers.WantRestart)))//перезапустить	
	mux.Handle("GET /api/servers/{id}/console",entered(watchConsole(deps.Servers,deps.Sessions,deps.Runner,deps.Closing,deps.Logger)))//смотреть консоль
	mux.Handle("POST /api/servers/{id}/command",entered(requireJSON(sendCommand(deps.Servers,deps.Watcher,deps.Runner,deps.Logger))))//команда в консоль
	mux.Handle("GET /api/servers/{id}/files/{path...}",entered(listFiles(deps.Servers,deps.Runner,deps.Logger)))//че в папке
	mux.Handle("GET /api/servers/{id}/file/{path...}",entered(getFile(deps.Servers,deps.Runner,deps.Logger)))//скачать файл
	mux.Handle("PUT /api/servers/{id}/upload/{hash}/{path...}",entered(putFile(deps.Servers,deps.Runner,deps.Logger)))//залить файл
	mux.Handle("DELETE /api/servers/{id}/file/{path...}",entered(deleteFile(deps.Servers,deps.Runner,deps.Logger)))//файл в корзину
	//все остальное в /api/ только после входа
	closed := http.NewServeMux()

	closed.HandleFunc("GET /api/hosts",listHosts(deps.Hosts,deps.Logger))//список хостов
	closed.HandleFunc("POST /api/hosts",requireJSON(createHost(deps.Hosts,deps.Logger)))//создание хоста
	closed.HandleFunc("GET /api/hosts/{id}",getHost(deps.Hosts,deps.Logger))//получение хоста
	closed.HandleFunc("PATCH /api/hosts/{id}",requireJSON(renameHost(deps.Hosts,deps.Logger)))//переименование хоста
	closed.HandleFunc("DELETE /api/hosts/{id}",deleteHost(deps.Hosts,deps.Logger))//удаление записи хоста
	closed.HandleFunc("PUT /api/hosts/{id}/key",requireJSON(setHostKey(deps.Hosts,deps.Logger)))//дать пк ключ
	closed.HandleFunc("GET /api/users",listUsers(deps.Users,deps.Logger))//список учеток
	closed.HandleFunc("POST /api/users",requireJSON(createUser(deps.Users,deps.Logger)))//создание учетки
	closed.HandleFunc("POST /api/users/{id}/disable",setUserDisabled(deps.Users,deps.Logger,true))//отключение учетки
	closed.HandleFunc("POST /api/users/{id}/enable",setUserDisabled(deps.Users,deps.Logger,false))//включение обратно
	closed.HandleFunc("POST /api/users/{id}/password",requireJSON(resetPassword(deps.Users,deps.Logger)))//темповый пароль вместо забытого
	closed.HandleFunc("DELETE /api/servers/{id}",pressServer(deps.Servers,deps.Watcher,deps.Logger,servers.WantDeleted))//удаление сервера
	closed.HandleFunc("PUT /api/servers/{id}/settings",requireJSON(changeSettings(deps.Servers,deps.Logger)))//смена настроек сервера
	closed.HandleFunc("GET /api/audit",listAudit(deps.Audit,deps.Logger))//просмотр аудита	
	closed.HandleFunc("POST /api/servers",requireJSON(createServer(deps.Servers,deps.Logger)))//создание сервера
	mux.Handle("/api/",requireLogin(deps.Sessions,deps.Logger,requireOwnPassword(requireAdmin(closed))))//вход, свой пароль, роль админа

	root := http.NewServeMux()
	root.HandleFunc("GET /healthz",health)//жива ли панель (слюна не надо)
	root.Handle("/api/",requireProof(deps.URL,deps.Sessions,used,deps.Logger,mux))//слюна девайса на каждом запросе
	
	return requestLogging(deps.Logger,root)
}