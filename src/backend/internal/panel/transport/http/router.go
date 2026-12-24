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
}
//=======================
// NewHandler создает маршрутизатор хттп запросов панели
func NewHandler(deps Deps) http.Handler{
	mux := http.NewServeMux() 
	// направляем запрос в обработчик
	mux.HandleFunc("GET /healthz", health)
	mux.HandleFunc("GET /api/hosts", listHosts(deps.Hosts,deps.Logger))
	//создание хоста
	mux.HandleFunc("POST /api/hosts",requireJSON(createHost(deps.Hosts,deps.Logger)))
	//получение хоста
	mux.HandleFunc("GET /api/hosts/{id}",getHost(deps.Hosts,deps.Logger))
	//переименование хоста
	mux.HandleFunc("PATCH /api/hosts/{id}",requireJSON(renameHost(deps.Hosts,deps.Logger)))
	//удаление записи хоста
	mux.HandleFunc("DELETE /api/hosts/{id}",deleteHost(deps.Hosts,deps.Logger))
	//вход и тормоз один на всю панель
	mux.HandleFunc("POST /api/login", requireJSON(login(deps.LoginChecker,deps.Sessions,deps.LoginJournal,auth.NewLoginLimiter(),deps.Logger)))
	//обмен длинного токена на новую пару
	mux.HandleFunc("POST /api/refresh",requireJSON(refresh(deps.Sessions,deps.LoginJournal,deps.Logger)))
	//выход, тела у запроса нет
	mux.HandleFunc("POST /api/logout",logout(deps.Sessions,deps.Logger))

	//оборачивание всех маршрутов
	return requestLogging(deps.Logger,mux)
}