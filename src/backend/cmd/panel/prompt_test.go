package main

import(
	"errors"
	"testing"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/auth"
)

//фейковый ввод промпта, отдаю ответы по очереди и запоминаем подсказки
type fakePrompt struct{
	answers []string // че будет вводить тело
	err error //если есть то ввод падает как ctrl+c
	prompts []string //какие подсказки показали
}

//фейковый ввод промпта, отдаю ответы по очереди и запоминаем подсказки
func (f *fakePrompt) read(prompt string)(string,error){
	f.prompts = append(f.prompts,prompt)
	if f.err != nil{return "",f.err}
	answer := f.answers[0]
	f.answers = f.answers[1:]

	return answer,nil
}
//проверка утечек
func acceptPassword(password string) error{return nil}
//============================================
//если пароль 2 раза тот же, то ретурним дело
func TestReadNewPassword(t *testing.T){
	const password = "vova vovanczik vovczik"
	fake := &fakePrompt{answers:[]string{password,password}}
	got,err := readNewPassword(fake.read,acceptPassword)
	if err != nil{t.Fatalf("неожиданная ошибка: %v",err)}
	if got != password{t.Fatal("ретурнился не тот пароль")}
	if len(fake.prompts) != 2{t.Fatalf("запросов ввода: получил %d, хотя 2",len(fake.prompts))}
}

//ошибки ввода
// несовпад, слабый пасс, сбой
func TestReadNewPasswordRejects(t *testing.T){
	errTerminal := errors.New("терминал закрыт")
	cases := []struct{
		name string
		answers []string
		readErr error
		wantErr error
		wantPrompts int
	}{
		//опечатка в повторе
		{"mismatch",[]string{"correct horse battery staple","correct horse battery stapel"},nil,errPasswordMismatch,2},
		//слабый пароль: повтор даже не спрашиваем
		{"weak_password",[]string{"short"},nil,auth.ErrInvalidPassword,1},
		//терминал закрыт: ошибка доходит наверх
		{"read_error",nil,errTerminal,errTerminal,1},
	}
	for _,tc := range cases{
		t.Run(tc.name, func(t *testing.T){
			fake := &fakePrompt{answers:tc.answers,err:tc.readErr}
			got,err := readNewPassword(fake.read,acceptPassword)
			if !errors.Is(err,tc.wantErr){t.Fatalf("получил %v, хотя %v",err,tc.wantErr)}
			if got != ""{t.Fatal("при ошибке вернулся непустой пароль")}
			if len(fake.prompts) != tc.wantPrompts{t.Fatalf("запросов ввода: получил %d, хотя %d", len(fake.prompts), tc.wantPrompts)}
		})
	}
}

//утекший пароль ОТКАЗ
func TestReadNewPasswordRejectsBreached(t *testing.T){
	const password = "usorokonozki40pisek"
	fake := &fakePrompt{answers:[]string{password}}
	var checked string
	
	got,err := readNewPassword(fake.read,func(password string) error{
		checked = password
		return errBreachedPassword
	})
	if got != ""{t.Fatal("при ошибке вернулся непустой пароль")}
	if !errors.Is(err,errBreachedPassword){t.Fatalf("получил %v, хотя errBreachedPassword",err)}
	if checked != password{t.Fatal("на проверку ушел не тот пароль")}
	if len(fake.prompts) != 1{t.Fatalf("запрос ввода: %d, хотя 1",len(fake.prompts))}
}