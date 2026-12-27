package console

import(
	"context"
	"fmt"
	"strings"
	"testing"
	"testing/synctest"	
)

//вьюер видит старые строки
//потом новые
func TestConsoleWatch(t *testing.T){
	synctest.Test(t,func(t *testing.T){
		c := New()
		for i := range 300{c.Write(fmt.Sprint("строка ",i+1))}

		ctx,cancel := context.WithCancel(t.Context())
		lines := c.Watch(ctx,0)

		if first := <-lines; first.N != 101 || first.Text != "строка 101"{t.Fatalf("первая: %+v, хотя 101",first)}
		for range 199{<-lines}
		c.Write("\x1b[31mvova\x1b[0m зашел\a")//красный цвет и писк
		last := <-lines
		if last.N != 301 || last.Text != "vova зашел"{t.Fatalf("новая: %+v",last)}

		cancel()
		synctest.Wait()
		if _,ok := <-lines; ok{t.Fatal("вьюер ушел, а канал открыт")}

		c.Write("пока тебя не было")
		if line := <-c.Watch(t.Context(),last.N); line.Text != "пока тебя не было"{t.Fatalf("после возврата: %+v",line)}

		fresh := New()
		fresh.Write("с нуля")
		if line := <-fresh.Watch(t.Context(),last.N); line.Text != "с нуля"{t.Fatalf("после пересоздания: %+v",line)}
	})
}

//спамит, один вьюер завис
//сервер и второй вьюер его не ждут
func TestConsoleFlood(t *testing.T){
	synctest.Test(t,func(t *testing.T){
		c := New()
		stuck,fast := c.Watch(t.Context(),0),c.Watch(t.Context(),0)
		for i := range 10000{
			c.Write(strings.Repeat("я",5000))
			if line := <-fast; line.N != int64(i+1) || len(line.Text) > maxLine+3{t.Fatalf("быстрый: строка %d, длина %d",line.N,len(line.Text))}
		}

		//завис и очнулся: видит скок пропустил
		for range len(stuck){<-stuck}
		c.Write("последняя")
		if line := <-stuck; line.Text != "... пропущено строк: 9701 ..."{t.Fatalf("зависший: %+v",line)}
		if line := <-stuck; line.Text != "последняя"{t.Fatalf("зависший: %+v",line)}
	})
}