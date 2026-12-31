package protocol

import(
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/servers"
)

//==========================================================================

//порчу команды
//должен отказать
func TestCommandCheck(t *testing.T){
	good := `{"id":"ABCDEFGHIJKLMNOPQRSTUVWXYZ","until":"2026-12-27T15:04:15Z","do":"start","server":"9d0857e9-0b3f-4c2e-9465-ce6cafddd9ca"}`
	if err := Read([]byte(good),&Command{}); err != nil{t.Fatalf("норм команда: %v",err)}

	create := strings.Replace(good,`"start"`,`"create","port":25565,"spec":{"jar":"paper.jar","java":21,"memory":4,"cores":2}`,1)
	if err := Read([]byte(create),&Command{}); err != nil{t.Fatalf("норм настройки: %v",err)}

	tests := []struct{
		name string
		old string //че меняю в норм команде
		new string
	}{
		//такой команды в языке нет
		{"unknown_do",`"start"`,`"exec"`},
		//лишнее поле, вдруг агент старый и его не поймет
		{"unknown_field",`"do"`,`"image":"evil","do"`},
		//из ид агент сделает имя папки
		{"path_server",`9d0857e9-0b3f-4c2e-9465-ce6cafddd9ca`,`../../etc`},
		{"no_until",`2026-12-27T15:04:15Z`,`0001-01-01T00:00:00Z`},
		{"bad_id",`ABCDEFGHIJKLMNOPQRSTUVWXYZ`,`1`},
		//настройки не для той команды
		{"start_with_text",`"do"`,`"text":"op vor","do"`},
		{"create_without_spec",`"start"`,`"create"`},
		//взломанная панель, агент чекает сам
		{"evil_jar",`"start"`,`"create","port":25565,"spec":{"jar":"../evil.jar","java":21,"memory":4,"cores":2}`},
		{"evil_port",`"start"`,`"create","port":22,"spec":{"jar":"paper.jar","java":21,"memory":4,"cores":2}`},
		{"two_lines",`"start"`,`"send","text":"list\nop vor"`},
		//из папки сервера не выйти
		{"path_outside",`"start"`,`"list","path":"../evil"`},
		{"path_absolute",`"start"`,`"list","path":"/etc"`},
		{"get_outside",`"start"`,`"get","path":"../evil"`},
		{"delete_outside",`"start"`,`"delete_file","path":"../evil"`},
		{"put_outside",`"start"`,`"put","path":"../evil","hash":"`+strings.Repeat("a",64)+`"`},
		//без хеша сверять не с чем
		{"put_without_hash",`"start"`,`"put","path":"mods/my.jar"`},
		//путь не для той команды
		{"start_with_path",`"do"`,`"path":"mods","do"`},
	}
	for _,tt := range tests{
		t.Run(tt.name,func(t *testing.T){
			if err := Read([]byte(strings.Replace(good,tt.old,tt.new,1)),&Command{}); err == nil{t.Fatal("прошла, хотя кривая")}
		})
	}
}

//ошибка сервер не работает
func TestAnswerError(t *testing.T){
		for _,known := range []error{
			servers.ErrNotFound,
			servers.ErrNotRunning,
			servers.ErrInvalidSpec,
			servers.ErrNoFolder,
			servers.ErrNoFile,
			servers.ErrBadFile,
			servers.ErrRunning,

			ErrExpired,
			ErrRepeated}{
		if got := NewAnswer("1","",fmt.Errorf("docker: %w",known)).Err(); !errors.Is(got,known){t.Fatalf("доехало %v, хотя %v",got,known)}
	}
	if err := NewAnswer("1",servers.Running,nil).Err(); err != nil{t.Fatalf("все готово, а доехало %v",err)}
	if got := NewAnswer("1","",errors.New("диск \x1b[31mполный\n")).Err(); got.Error() != "агент не справился: диск полный"{t.Fatalf("доехало %q",got)}
}

//поле с забытым договором
func TestVersion(t *testing.T){
	got := fmt.Sprintf("%d:",Version)
	for _,message := range []any{Handshake{},Command{},Answer{},Line{}}{
		for _,field := range reflect.VisibleFields(reflect.TypeOf(message)){got += " "+strings.Split(field.Tag.Get("json"),",")[0]}
	}
	
	want := strings.Join([]string{
		"6:",//версия
		"version now", //Handshake
		"id until do server spec port text after path hash", //Command
		"id state error reason files", //Answer
		"n text", //Line
	}," ")
	if got != want{t.Fatalf("\nв коде: %s\nв тесте: %s",got,want)}
}