package main

import(
	"context"
	"errors"
	"testing"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/auth"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/users"
)

//базы нет, запоминаем что пришло в create
type fakeUserCreator struct{
	calls int //сколько раз вызвали create
	username string
	hash string
	role users.Role
	err error //если задана, ретурним это как тру база
}

func (f *fakeUserCreator) Create(ctx context.Context, username string, passwordHash string, role users.Role)(users.User,error){
	f.calls++
	f.username, f.hash, f.role = username,passwordHash, role
	if f.err != nil{return users.User{}, f.err}
	
	return users.User{ID:"fake-id",Username:username,Role:role},nil
}
//=====================================================================================
//админ создается с рольюадмина, в сторедж уходит хеш
func TestCreateAdmin(t *testing.T){
	const password = "supervova rasskaziwaet lore"
	fake := &fakeUserCreator{}
	user,err := createAdmin(context.Background(),fake,"Admin",password)
	if err != nil{t.Fatalf("неожиданная ошибка: %v",err)}
	if fake.calls != 1{t.Fatalf("вызовов cretae: получил %d, ожидал 1",fake.calls)}
	if fake.username != "admin"{t.Fatalf("имя: %q, хотя admin", fake.username)}
	if fake.role != users.RoleAdmin || user.Role != users.RoleAdmin{t.Fatalf("роль получена %q, хотя admin", fake.role)}
	if fake.hash == password{t.Fatal("в сторедж ушел открытый пароль")}

	ok,err := auth.VerifyPassword(password,fake.hash)
	if err != nil || !ok{t.Fatalf("засейвленный хеш не принимает пароль: %v, %v",ok,err)}
}

//плохие данные отсекаются ДО стореджа, ошибки стореджа не теряются
func TestCreateAdminRejectsInvalid(t *testing.T){
	cases := []struct{
		name string
		username string
		password string
		storeErr error
		wantErr error
		wantCalls int //сколько раз дошли до create
	}{
		//плохое имя
		{"incalid_username","ad.min","supervova rasskaziwaet lore", nil,users.ErrInvalidUsername,0},
		//слабый пароль
		{"123456","admin","short",nil,auth.ErrInvalidPassword,0},
		//имя занято
		{"username_taken","admin","supervova rasskaziwaet lore", users.ErrUsernameTaken,users.ErrUsernameTaken,1},
	}
	for _,tc := range cases{
		t.Run(tc.name, func(t *testing.T){
			fake := &fakeUserCreator{err:tc.storeErr}
			user,err := createAdmin(context.Background(),fake,tc.username,tc.password)
			if !errors.Is(err,tc.wantErr){t.Fatalf("получил %v, хотя %v", err,tc.wantErr)}
			if user.ID != ""{t.Fatalf("при ошибке вернулся непустой юзер %q",user.ID)}
			if fake.calls != tc.wantCalls{t.Fatalf("вызовов create: получил %d хотя %d",fake.calls,tc.wantCalls)}
		})
	}
} 
