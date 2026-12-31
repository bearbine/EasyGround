package servers

import(
	"context"
	"errors"


	"github.com/bearbine/EasyGround/src/backend/internal/panel/servers/console"
)

//че щас с сервом на сервере
type State string
const(
	Stopped State = "stopped" //остановлен
	Starting State = "starting" //запускается
	Running State = "running" //работает
	Stopping State = "stopping" //останавливается
	Crashed State = "crashed" //упал сам
)

//такого сервера нету
var ErrNotFound = errors.New("сервер не найден")
//пк тихо, команда дошла или нет, хз
var ErrOffline = errors.New("нет связи с пк")
//команду слать некому, серв стоит
var ErrNotRunning = errors.New("сервер не работает")

//============================================================================

//раннер серверов
//пока что фейк
type Runner interface{
	Create(ctx context.Context,id string,port int,spec Spec) error //готовит сервер без запуска и обновляет настройки
	Start(ctx context.Context,id string) error //врубает серв
	Stop(ctx context.Context,id string) error //вырубает серв
	Delete(ctx context.Context,id string) error //снос
	State(ctx context.Context, id string) (State,error) //стейт серва(состояние)
	Console(ctx context.Context,id string,after int64)(<-chan console.Line,error) //смотреть консоль
	Send(ctx context.Context,id,command string) error //послать команду
	List(ctx context.Context, id,path string)([]File,error) //че в папке
	Get(ctx context.Context,id,path string)(Content,error) //скачать файл
	Put(ctx context.Context,id,path,hash string,file Content) error//залить файл
	DeleteFile(ctx context.Context,id,path string) error //файл в корзину
}
