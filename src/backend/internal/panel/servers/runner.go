package servers

import(
	"context"
	"errors"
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

//============================================================================

//раннер серверов
//пока что фейк
type Runner interface{
	Create(ctx context.Context,id string,spec Spec) error //готовит сервер без запуска
	Start(ctx context.Context,id string) error //врубает серв
	Stop(ctx context.Context,id string) error //вырубает серв
	Delete(ctx context.Context,id string) error //снос
	State(ctx context.Context, id string) (State,error) //стейт серва(состояние)
}
