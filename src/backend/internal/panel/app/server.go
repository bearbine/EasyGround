package app

import (
	"net/http"
	"time"

	"github.com/bearbine/EasyGround/src/backend/internal/proxy"
)

//===============================
// newServer создаст настройки без запуска
func newServer(addr string, handler http.Handler) *http.Server{
	return &http.Server{
		Addr:addr,
		Handler: handler,

		//макс получение
		ReadHeaderTimeout:5*time.Second,
		//макс время чтения запроса вместе с телом
		ReadTimeout:10*time.Second,
		//срок записи ответа после получения заголовков запроса
		WriteTimeout:15*time.Second,
		//макс простой
		IdleTimeout:60*time.Second,

	}
}

//беру адрес клиента из заголовка гейта
//в сокете адреса нет
func fromGate(next http.Handler) http.Handler{
	return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		r.RemoteAddr = r.Header.Get(proxy.AddrHeader)
		next.ServeHTTP(w,r)
	})
}