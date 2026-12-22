package main

import(
	"bytes"
	"context"
	"errors"
	"testing"
)

//фейк отвечает тем что задал тест
type fakeBreachChecker struct{
	breached bool
	err error 
} 

//фейк проверка
func(f fakeBreachChecker) IsBreached(ctx context.Context, password string)(bool,error){return f.breached,f.err}
//=============================
//утекший пароль ОТКАЗАНО, если МОЛЧИТ то варнинг и даем добро
func TestCheckBreached(t *testing.T){
	cases := []struct{
		name string
		checker fakeBreachChecker
		wantErr error
		wantWarning bool //хочет ли варнинг
	}{
		//пароль есть в утечках: отказ
		{"breached",fakeBreachChecker{breached:true},errBreachedPassword,false},
		//пароль чистый: пропускаем молча
		{"clean",fakeBreachChecker{},nil,false},
		//HIBP не ответил: пропускаем, но человек обязан об этом узнать
		{"unavailable",fakeBreachChecker{err:errors.New("нет сети")},nil,true},
	}
	for _,tc := range cases{
		t.Run(tc.name,func(t *testing.T){
			var warn bytes.Buffer
			err := checkBreached(context.Background(),tc.checker,"loha idiczustutzuby",&warn)
			if !errors.Is(err,tc.wantErr){t.Fatalf("получил %v, хотя %v", err,tc.wantErr)}
			if (warn.Len()>0) != tc.wantWarning{t.Fatalf("варнинг: получил %q, хотя %v",warn.String(),tc.wantWarning)}

		})
	}
}