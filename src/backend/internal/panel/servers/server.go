package servers

import(
	"errors"
	"time"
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
	CreatedAt time.Time
}

var ErrInvalidName = errors.New("некорректное название сервера")
var ErrNoOwner = errors.New("такого юзера нет")
var ErrNoHost = errors.New("такого пк нет")
var ErrNoPort = errors.New("на этом пк кончились порты")

