package auth

import(
	"testing"
	"testing/synctest"
	"time"
)
//================================
//5 попыток свободно, дальше ип уходит на вейт 1мин,и так по нарастующей
//если что то время внутри synctest нереал
func TestLoginLimiterSlowsDown(t *testing.T){
	synctest.Test(t, func(t *testing.T){
		limiter := NewLoginLimiter()
		
		for i := range 5{
			if wait := limiter.Try("192.168.1.50"); wait != 0{t.Fatalf("попытка %d: ждать %v, ожидать 0",i+1,wait)}
		}
		if wait := limiter.Try("192.168.1.50"); wait != time.Minute{t.Fatalf("попытка 6: ждать %v,ожидал 1мин",wait)}
		if wait := limiter.Try("192.168.1.10"); wait != 0{t.Fatalf("другой адрес: ждать %v, ожидал 0",wait)}

		time.Sleep(time.Minute)
		if wait := limiter.Try("192.168.1.50"); wait != 0{t.Fatalf("после слипа: ждать %v, ожидал 0",wait)}
		if wait := limiter.Try("192.168.1.50"); wait != 2*time.Minute{t.Fatalf("после слипа: ждать: %v, ожидал 2мин",wait)}
	})
}
//успешный вход ретурнит попытку но ошибки не делетит
func TestLoginLimiterSuccess(t *testing.T){
	synctest.Test(t, func(t *testing.T){
		limiter := NewLoginLimiter()
		//50 тру входов
		for i := range 50{
			if wait := limiter.Try("192.168.1.50"); wait != 0{t.Fatalf("тру вход %d: ждать %v, ждал 0",i+1,wait)}
			limiter.Success("192.168.1.50")
		}
		//4фейла и вход
		for range 4{limiter.Try("192.168.1.50")}
		limiter.Try("192.168.1.50")
		limiter.Success("192.168.1.50")

		if wait := limiter.Try("192.168.1.50"); wait != 0{t.Fatalf("5 фейл: ждать %v, ждал 0",wait)}
		if wait := limiter.Try("192.168.1.50"); wait != time.Minute{t.Fatalf("по 5том фейле: ждать %v, ждал 1мин",wait)}
	})
}
//вейт не растет больше 15 мин, а через час чистит адрес 
func TestLoginLimiterMaxWaitAndForget(t *testing.T){
	synctest.Test(t, func(t *testing.T){
		limiter := NewLoginLimiter()
		//30 ошибок, после каждой жду 15мин
		for i := range 30{
			if wait := limiter.Try("192.168.1.50"); wait != 0{t.Fatalf("ошибка %d: ждать %v, ожидал 0",i+1,wait)}
			time.Sleep(15*time.Minute)
		}

		limiter.Try("192.168.1.50")
		if wait := limiter.Try("192.168.1.50"); wait != 15*time.Minute{t.Fatalf("потолок: ждать %v, хотя 15мин",wait)}
		time.Sleep(time.Hour)

		for i := range 5{
			if wait := limiter.Try("192.168.1.50"); wait != 0{t.Fatalf("после часа, попытка: %d: ждать %v, ждал 0",i+1,wait)}
		}

	})
}