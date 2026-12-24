package users

import(
	"time"
)

//учетка панели БЕЗ хеша пароля
// хеш отдаем отдельно и ТОЛЬКО для ВХОДА что бы тот не
//убежал в логи или апи
type User struct{
	ID string //UUID 
	Username string //юзер
	Role Role //admin или user
	CreatedAt time.Time //когда создана учетка
	DisabledAt *time.Time //nil = активна, иначе время блока
	TempPasswordUntil *time.Time//nil = пароль постоянный, иначе темповый
}
