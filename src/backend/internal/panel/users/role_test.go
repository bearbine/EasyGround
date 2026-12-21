package users

import(
	"errors"
	"testing"
)

//====================
//проверка разбора роли
//точные админ и юзер
func TestParseRole(t*testing.T){
	tests := []struct{
		input string
		want Role
		err error
	}{
		{"admin",RoleAdmin,nil},
		{"user",RoleUser,nil},
		{"Admin","",ErrInvalidRole},
		{"root","",ErrInvalidRole},
		{"","",ErrInvalidRole},
	}

	for _,tt := range tests{
		t.Run(tt.input,func(t*testing.T){
			got,err := ParseRole(tt.input)
			if !errors.Is(err,tt.err){t.Fatalf("ошибка: получил %v, хотя %v",err,tt.err)}
			if got != tt.want{t.Fatalf("роль: получил %q, хотя %q", got,tt.want)}
		})
	}
}