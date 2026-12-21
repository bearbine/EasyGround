package auth

import(
	"errors"
	"strings"
	"testing"
)

//==============================
//проверяем что хеш принимает верный пароль и шлет на три буквы другой
func TestHashPasswordVerify(t*testing.T){
	encoded,err := HashPassword("supersecretsuperperfectpollubpassword")
	if err != nil{t.Fatalf("неожиданная ошибка: %v",err)}
	//в строке алгоритм и версия для параметров
	if !strings.HasPrefix(encoded,"$argon2id$v=19$"){t.Fatalf("формат: получил %q",encoded)}

	ok,err := VerifyPassword("supersecretsuperperfectpollubpassword",encoded)
	if err != nil || !ok{t.Fatalf("верный пароль: получил %v, %v",ok,err)}
	//чужое не пройдет
	ok,err = VerifyPassword("wrong pass",encoded)
	if err != nil || ok{t.Fatalf("неверный пароль: получил %v, %v",ok,err)}
}

//используем соль что бы пароли давали разный хеш
func TestHashPasswordUsesSalt(t *testing.T){
	first,err := HashPassword("password")
	if err != nil{t.Fatalf("неожиданная ошибка: %v",err)}
	second,err := HashPassword("password")
	if err != nil{t.Fatalf("неожиданная ошибка: %v",err)}
	if first == second{t.Fatalf("одинаковые хеши: соль не юзаетса")}
}

//испорченная строка хеша шлется на три ошибкой, это не пароль
func TestVerifyPasswordRejectsMalformed(t *testing.T){
	tests := []struct{
		name string
		encoded string
	}{
		//пустая строка вместо хеша
		{"empty",""},
		//другой вариант argon2, мы принимаем только argon2id
		{"other_algorithm","$argon2i$v=19$m=65536,t=3,p=4$c2FsdHNhbHRzYWx0c2FsdA$aGhoaGhoaGhoaGhoaGhoaGhoaGhoaGhoaGhoaGhoaGg"},
		//неизвестная версия алгоритма
		{"wrong_version","$argon2id$v=16$m=65536,t=3,p=4$c2FsdHNhbHRzYWx0c2FsdA$aGhoaGhoaGhoaGhoaGhoaGhoaGhoaGhoaGhoaGhoaGg"},
		//параметры не числа
		{"bad_params","$argon2id$v=19$m=x,t=3,p=4$c2FsdHNhbHRzYWx0c2FsdA$aGhoaGhoaGhoaGhoaGhoaGhoaGhoaGhoaGhoaGhoaGg"},
		//соль не в base64
		{"bad_salt","$argon2id$v=19$m=65536,t=3,p=4$!!!$aGhoaGhoaGhoaGhoaGhoaGhoaGhoaGhoaGhoaGhoaGg"},
		//нет части с хешем
		{"missing_hash","$argon2id$v=19$m=65536,t=3,p=4$c2FsdHNhbHRzYWx0c2FsdA"},
		//подмененная память 4 ТиБ: проверка не должна съесть сервер
		{"huge_memory","$argon2id$v=19$m=4294967295,t=3,p=4$c2FsdHNhbHRzYWx0c2FsdA$aaGhoaGhoaGhoaGhoaGhoaGhoaGhoaGhoaGhoaGhoaGg"},
				//ноль проходов: argon2 паникует, проверка должна отказать раньше
		{"zero_time","$argon2id$v=19$m=65536,t=0,p=4$c2FsdHNhbHRzYWx0c2FsdA$aGhoaGhoaGhoaGhoaGhoaGhoaGhoaGhoaGhoaGhoaGg"},
		//ноль потоков: тоже паника внутри argon2
		{"zero_threads","$argon2id$v=19$m=65536,t=3,p=0$c2FsdHNhbHRzYWx0c2FsdA$aGhoaGhoaGhoaGhoaGhoaGhoaGhoaGhoaGhoaGhoaGg"},
	}

	for _,tt := range tests{
		t.Run(tt.name, func(t *testing.T){
			ok,err := VerifyPassword("password",tt.encoded)
			if !errors.Is(err,ErrInvalidHash){t.Fatalf("ошибка получил %v, хотя %v", err,ErrInvalidHash)}
			if ok{t.Fatal("испорченный хеш принят")}
		})
	}
}