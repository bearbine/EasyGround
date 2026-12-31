package protocol

import(
	"errors"
	"fmt"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/servers"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/servers/console"
)

var ErrExpired = errors.New("команда просрочена")
var ErrRepeated = errors.New("команда уже была")

//ошибки для двоих сторон
var codes = map[string]error{
	"not_found":servers.ErrNotFound,
	"not_running":servers.ErrNotRunning,
	"invalid_spec":servers.ErrInvalidSpec,
	"no_folder":servers.ErrNoFolder,
	"no_file":servers.ErrNoFile,
	"bad_file":servers.ErrBadFile,
	"running":servers.ErrRunning,

	"bad_message":ErrBadMessage,
	"expired":ErrExpired,
	"repeated":ErrRepeated,
}

//================================================================

//ответ агента
func NewAnswer(id string,state servers.State,err error) Answer{
	if err == nil{return Answer{ID:id,State:state}}
	for code,known := range codes{if errors.Is(err,known){return Answer{ID:id,Error:code}}}
	
	reason := []rune(console.Clean(err.Error()))

	return Answer{ID:id,Error:"failed",Reason:string(reason[:min(len(reason),maxReason)])}
}

//ошбика из ответа
func (a Answer) Err() error{
	if a.Error == ""{return nil}
	if known,ok := codes[a.Error]; ok{return known}

	return fmt.Errorf("агент не справился: %s",console.Clean(a.Reason))
}