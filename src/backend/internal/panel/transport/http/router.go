package httptransport

import (
	"net/http"
	"log/slog"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/auth"
)

type Deps struct{
	Logger *slog.Logger//лог панели
	Hosts HostStore//сторедж хостов
	LoginChecker LoginChecker//проверка имени и пароля
	LoginJournal LoginJournal//аудит входов
	Sessions SessionStore //сесиии и токены
	Users UserStore//учетки панели
}
//=======================
// NewHandler создает маршрутизатор хттп запросов панели
func NewHandler(deps Deps) http.Handler{
	mux := http.NewServeMux() 
	//открыто без входа
	mux.HandleFunc("GET /healthz",health)//жива ли панель
	mux.HandleFunc("POST /api/login",requireJSON(login(deps.LoginChecker,deps.Sessions,deps.LoginJournal,auth.NewLoginLimiter(),deps.Logger)))//вход и тормоз один на всю панель
	mux.HandleFunc("POST /api/refresh",requireJSON(refresh(deps.Sessions,deps.LoginJournal,deps.Logger)))//обмен длинного токена на новую пару
	mux.HandleFunc("POST /api/logout",logout(deps.Sessions,deps.Logger))//выход, тела у запроса нет

	//все остальное в /api/ только после входа
	closed := http.NewServeMux()

	closed.HandleFunc("GET /api/hosts",listHosts(deps.Hosts,deps.Logger))//список хостов
	closed.HandleFunc("POST /api/hosts",requireJSON(createHost(deps.Hosts,deps.Logger)))//создание хоста
	closed.HandleFunc("GET /api/hosts/{id}",getHost(deps.Hosts,deps.Logger))//получение хоста
	closed.HandleFunc("PATCH /api/hosts/{id}",requireJSON(renameHost(deps.Hosts,deps.Logger)))//переименование хоста
	closed.HandleFunc("DELETE /api/hosts/{id}",deleteHost(deps.Hosts,deps.Logger))//удаление записи хоста
	closed.HandleFunc("GET /api/users",listUsers(deps.Users,deps.Logger))//список учеток
	closed.HandleFunc("POST /api/users",requireJSON(createUser(deps.Users,deps.Logger)))//создание учетки
	mux.Handle("/api/",requireLogin(deps.Sessions,deps.Logger,requireOwnPassword(requireAdmin(closed))))//вход, свой пароль, роль админа

	//оборачивание всех маршрутов
	return requestLogging(deps.Logger,mux)
}