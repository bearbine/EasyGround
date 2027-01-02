package protocol

import(
	"errors"
	"fmt"
	"regexp"
	"slices"
	"time"
	"unicode/utf8"
	json "encoding/json/v2"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/servers"	
)

//агент говорит тут свою версию
const VersionHeader = "Easyground-Protocol"

//больше этого одно сообщение не бывает
//режет тот кто читает из сети
const MaxMessage = 4096
const MaxAnswer = 1<<20 //1мб

//че делать
type Do string
const(
	Create Do = "create" //подготовить или обновить настройки
	Start Do = "start" //врубить
	Stop Do = "stop" //вырубить
	Delete Do = "delete" //снести
	State Do = "state" //че щас с ним
	Send Do = "send" //команда в консоль
	Console Do = "console" //смотреть консоль
	List Do = "list" //че в папке
	Get Do = "get"//скачать файл
	Put Do = "put"//залить файл
	DeleteFile Do = "delete_file"//файл в корзину
)

const Version = 7//договор

//рукопожатие
type Handshake struct{
	Version int `json:"version"`
	Now time.Time `json:"now"`//от времени панели
}

//панель просит
type Command struct{
	ID string `json:"id"`//номер
	Until time.Time `json:"until"`//до скольки годна
	Do Do `json:"do"`// че делать
	Server string `json:"server"`//ид серва
	Spec *servers.Spec `json:"spec,omitzero"` //ток для create
	Port int `json:"port,omitzero"` ///ток для create
	Text string `json:"text,omitzero"` //ток для send
	After int64 `json:"after,omitzero"` //ток для console
	Path string `json:"path,omitzero"` // ток для list,get
	Hash string `json:"hash,omitzero"` //ток для put
}

//агент отвечает
type Answer struct{
	ID string `json:"id"`//номер команды
	State servers.State `json:"state,omitzero"`//ток для state
	Error string `json:"error,omitzero"`
	Reason string `json:"reason,omitzero"` //че случилось, для лога
	Files []servers.File `json:"files,omitzero"` //ток для list
}

//строка консоли
type Line struct{
	N int64 `json:"n"` //номер
	Text string `json:"text"`
}

const maxReason = 300

var ErrBadMessage = errors.New("непонятное сообщение")
var(
 	number = regexp.MustCompile(`^[A-Z2-7]{26}$`) //номер от rand.Text
	serverID = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`) //uuid, из него агент сделает имя папки
	states = []servers.State{
		"",
		servers.Stopped,
		servers.Starting,
		servers.Running,
		servers.Stopping,
		servers.Crashed,
	}
)

//=============================================================

//разбор одного сообщения
func Read(text []byte,message interface{Check() error}) error{
	if err := json.Unmarshal(text,message,json.RejectUnknownMembers(true)); err != nil {return fmt.Errorf("%w: %w",ErrBadMessage,err)}

	return message.Check()
}

//не тот договрор в хендшейке
func (h Handshake) Check() error{
	if h.Version != Version || h.Now.IsZero(){return fmt.Errorf("%w: у панели версия %d, а у меня %d",ErrBadMessage,h.Version,Version)}

	return nil
}

//агент чекает команду
func (c Command) Check() error{
	if !number.MatchString(c.ID) || !serverID.MatchString(c.Server) || c.Until.IsZero(){return fmt.Errorf("%w: номер, сервер или срок",ErrBadMessage)}
	if (c.Spec != nil) != (c.Do == Create) || 
	(c.Port != 0) != (c.Do == Create) || 
	(c.Text != "") != (c.Do == Send) || 
	(c.Path != "") != (c.Do == List || c.Do == Get || c.Do == Put || c.Do == DeleteFile) || 
	(c.Hash != "") != (c.Do == Put) || 
	c.After < 0 || 
	c.After > 0 &&
	c.Do != Console{return fmt.Errorf("%w: не те данные для %q",ErrBadMessage,c.Do)}
	
	//если что я заметил что тут сломался форматирование немного
	//пусть будет так
	//у меня и так оно свое
	switch c.Do{
		case Create://настройки чекаю второй раз
			if c.Port < servers.MinPort || c.Port > servers.MaxPort {return fmt.Errorf("%w: порт %d",ErrBadMessage,c.Port)}
		return c.Spec.Validate()
		case Send://текст тоже
			_,err := servers.CheckCommand(c.Text)
		return err
		case List,Get,DeleteFile:
		return servers.CheckPath(c.Path)
		case Put:
		return errors.Join(servers.CheckPath(c.Path),servers.CheckHash(c.Hash))
		case Start,Stop,Delete,State,Console://данных нету
		return nil
	}
	return fmt.Errorf("%w: команда %q",ErrBadMessage,c.Do)
}

//панель чекает ответ
func (a Answer) Check() error{
	if !number.MatchString(a.ID) || !slices.Contains(states,a.State) || utf8.RuneCountInString(a.Reason) > maxReason{return fmt.Errorf("%w: ответ",ErrBadMessage)}
	return nil
}

//панель чекает строку в консоли
func (l Line) Check() error{
	if l.N < 1{return fmt.Errorf("%w: строка консоли",ErrBadMessage)}

	return nil	
}
