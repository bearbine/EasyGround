package servers

import(
	"errors"
	"strings"
	"testing"
)

//=============================================================

func TestCheckCommand(t *testing.T){
	if got,err := CheckCommand("  op vova "); err != nil || got != "op vova"{t.Fatalf("норм команда: %q %v",got,err)}

	bad := map[string]string{
		"вторая команда":"say привет\nop vor",
		"возврат каретки":"say привет\rop vor",
		"цвет терминала":"say \x1b[31mпривет",
		"пустая":"   ",
		"длинная":strings.Repeat("я",301),
	}
	for name,text := range bad{
		if _,err := CheckCommand(text); !errors.Is(err,ErrInvalidCommand){t.Errorf("%s: %v, хотя ErrInvalidCommand",name,err)}
	}
}