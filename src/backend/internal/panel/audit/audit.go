package audit

import (
	"net/netip"
)

//кто делает действие и откуда
type Actor struct{
	ID string //UUID учетки
	Username string///имя для аудита
	Addr netip.Addr //адрес запроса
}

//вид события
type Event string
const(
	UserCreate Event = "user_create" //создал учетку
	UserDisable Event = "user_disable" //отключил
	UserEnable Event = "user_enable" //включил обратно
	PasswordReset Event = "password_reset" //выдал темповый вместо забытого
	PasswordChange Event = "password_change" //сменил свой
	HostCreate Event = "host_create"// добавил хост
	HostRename Event = "host_rename"//переименовал
	HostDelete Event = "host_delete"//удалил
	Login Event = "login" //вход или попытка входа
	TokenReuse Event = "token_reuse" //повтор старого токена
	TokenStolen Event = "token_stolen" //токен пришел не с овнер девайса
	ServerCreate Event = "server_create" //создал игровой сервер
	ServerStart Event = "server_start" //врубил
	ServerStop Event = "server_stop"//вырубил
	ServerRestart Event = "server_restart" //перезапустил
	ServerDelete Event = "server_delete" //удалил
	ServerCommand Event = "server_command" //послал команду в консоль
	ServerSettings Event = "server_settings" //поменял настройки
	FileGet Event = "file_get"//скачал файл
	FilePut Event = "file_put" //залил файл 
	FileDelete Event = "file_delete" //удалил файл
	HostKey Event = "host_key" //дал пк ключ
)

//==============================================

