package servers

import(
	"errors"
	"time"
)

//порты для игроков
const(
	MinPort = 25565
	MaxPort = 25664
)

//сервер в базе
type Server struct{
	ID string //UUID
	Name string //как назвали
	OwnerID string //чей он
	Owner string //имя хозяина
	HostID string //на каком пк
	Host string //как пк зовут
	Port int //порт для игроков
	Spec //настройки
	Wanted Wanted //хочу что то
	CreatedAt time.Time
}

//чего хотят от сервера
type Wanted string
const(
	WantRunning Wanted = "running" // хочу что бы работал
	WantStopped Wanted = "stopped" // хочу что бы остановился
	WantDeleted Wanted = "deleted" // хочу что бы удалился
	WantRestart Wanted = "restarting" // хочу что бы перезапустился
)

var ErrInvalidName = errors.New("некорректное название сервера")
var ErrNoOwner = errors.New("такого юзера нет")
var ErrNoHost = errors.New("такого пк нет")
var ErrNoPort = errors.New("на этом пк кончились порты")

