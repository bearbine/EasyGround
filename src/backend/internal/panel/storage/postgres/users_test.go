package postgres

import(
	"context"
	"testing"
	"time"
)

//корректный по формату хеш для вставок в тестах
const testPasswordHash = "$argon2id$v=19$m=65536,t=3,p=4$c2FsdHNhbHRzYWx0c2FsdA$aGhoaGhoaGhoaGhoaGhoaGhoaGhoaGhoaGhoaGhoaGg"

//==================================================
//проверяем ограничения таблицы юзеров под прикладой ролью
//23514б 23505 (check, repeat unique name)
func TestUsersConstraints(t *testing.T){
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	appPool := openTestDB(t,ctx,"TEST_APP_DATABASE_URL","easyground_app")
	insert := func(username, hash, role string) string{return "INSERT INTO public.users (username, password_hash, role) VALUES (" +username + ", '" + hash + "', '" + role + "')"}
	cases := []struct{
		name string
		query string
		code string
	}{
		//контрольный случай: правильная учетка обязана вставиться
		{"valid_user", insert("'valid-user'", testPasswordHash, "user"), ""},
		//заглавные буквы запрещены: admin и Admin не должны быть разными
		{"username_uppercase", insert("'Admin'", testPasswordHash, "user"), "23514"},
		//кириллическая а вместо латинской: двойник admin
		{"username_cyrillic", insert(`U&'\0430dmin'`, testPasswordHash, "user"), "23514"},
		//слишком короткое имя
		{"username_short", insert("'ab'", testPasswordHash, "user"), "23514"},
		//слишком длинное имя, 33 символа
		{"username_long", insert("repeat('a', 33)", testPasswordHash, "user"), "23514"},
		//пробел внутри имени
		{"username_space", insert("'ad min'", testPasswordHash, "user"), "23514"},
		//открытый пароль вместо хеша база не принимает
		{"password_plaintext", insert("'plain-user'", "hunter2", "user"), "23514"},
		//неизвестная роль
		{"role_unknown", insert("'root-user'", testPasswordHash, "root"), "23514"},
		//одно имя дважды: вторая вставка нарушает UNIQUE
		{"username_duplicate",
			insert("'dup-user'", testPasswordHash, "user") + "; " +
			insert("'dup-user'", testPasswordHash, "user"), "23505"},
	}
	for _,tc := range cases{t.Run(tc.name,func(t *testing.T){assertSQLState(t,ctx,appPool,tc.query,tc.code)})}
}
