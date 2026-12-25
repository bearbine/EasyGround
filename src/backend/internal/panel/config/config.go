package config

import (
	"errors"
	"os"
	"strings"
)
//настройки панели
type Config struct{
	DatabaseURL string
	AuditKeyFile string
}
//=============================
//читает настройки из окружения процесса
func Load() (Config,error) {
	cfg := Config{
		DatabaseURL: os.Getenv("DATABASE_URL"),
		AuditKeyFile: os.Getenv("AUDIT_KEY_FILE"),
	}

	// не запускаем приложение с отсутствующей настройкой базы
	if strings.TrimSpace(cfg.DatabaseURL) ==""{return Config{},errors.New("не задана переменная DATABASE_URL")}
	
	return cfg,nil
}