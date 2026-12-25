package app

import(
	"context"
	"errors"
	"io/fs"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/audit"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/config"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/storage/postgres"
)

var errAuditKeyLost = errors.New("в аудите есть записи а файла с ключом нет. верни файл из копии")

//===============================================

//ключ аудита из файла
func openAuditKey(ctx context.Context,cfg config.Config)([]byte,error){
	if cfg.AuditKeyFile == ""{return nil,errors.New("не задана переменная AUDIT_KEY_FILE")}
	key,err := audit.LoadKey(cfg.AuditKeyFile)
	if !errors.Is(err,fs.ErrNotExist){return key,err}

	pool,err := postgres.Open(ctx,cfg.DatabaseURL,nil)
	if err != nil{return nil,err}

	defer pool.Close()

	empty,err := postgres.NewAuditStore(pool).Empty(ctx)
	if err != nil{return nil,err}
	if !empty{return  nil,errAuditKeyLost}

	return audit.CreateKey(cfg.AuditKeyFile)
}
