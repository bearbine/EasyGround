package config

import (
	"errors"
	"os"
	"strings"
)
//настройки панели
type Config struct{
	DatabaseURL string //урл датабазы
	KeeperSocket string //где кипер
	AuditCheckpoint string //докуда аудит проверен
	GateSocket string //гейт для клиентов
	DoorSocket string //дверь для пк
}
//=============================
//читает настройки из окружения процесса
func Load() (Config,error) {
	cfg := Config{
		DatabaseURL: os.Getenv("DATABASE_URL"),
		KeeperSocket: os.Getenv("KEEPER_SOCKET"),
		AuditCheckpoint: os.Getenv("AUDIT_CHECKPOINT"),
		GateSocket: os.Getenv("GATE_SOCKET"),
		DoorSocket: os.Getenv("DOOR_SOCKET"),
	}

	// не запускаем приложение с отсутствующей настройкой базы
	if strings.TrimSpace(cfg.DatabaseURL) ==""{return Config{},errors.New("не задана переменная DATABASE_URL")}
	if cfg.KeeperSocket == "" || cfg.AuditCheckpoint == "" || cfg.GateSocket == "" || cfg.DoorSocket == ""{return Config{},errors.New("не заданы переменные KEEPER_SOCKET и AUDIT_CHECKPOINT и GATE_SOCKET и DOOR_SOCKET")}
	
	return cfg,nil
}