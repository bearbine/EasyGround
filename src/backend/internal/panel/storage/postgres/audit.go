package postgres

import(
	"context"
	"fmt"
	"net/netip"
	"errors"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/audit"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/users"
	
)

//пишет аудит через общий пул связи
type AuditStore struct{pool *pgxpool.Pool}
//использую уже открытый пул
func NewAuditStore(pool *pgxpool.Pool) *AuditStore{return &AuditStore{pool:pool}}

//================================================
const auditKeyName = "easyground_audit_key"//лежит тут ключ аудита
const auditQueue = 1202 //номер очереди на запись, число любое может быть. ГЛАВНОЕ ТОЛЬКО ОДНО

var errNoAuditKey = errors.New("нет ключа аудита")
//========================

//записывает одну попытку входа
//нейм берем из таблицы юзеров, для нейма которого нет null
func(s *AuditStore) AddLogin(ctx context.Context,username string,addr netip.Addr, success bool) error{
	normalized,err := users.NormalizeUsername(username)
	if err != nil{normalized = ""}
	err = pgx.BeginFunc(ctx,s.pool,func(tx pgx.Tx) error{
		record := audit.Record{Event:audit.Login,Success:success,Addr:addr}
		err := tx.QueryRow(ctx,"SELECT username FROM public.users WHERE username = $1",normalized).Scan(&record.Username)
		if err != nil && !errors.Is(err,pgx.ErrNoRows){return err}
		return appendAudit(ctx,tx,record)
	})
	if err != nil{return fmt.Errorf("запись входа в аудит: %w",err)}
	
	return nil
}

//записывает повтор длинного токена
func(s *AuditStore) AddTokenReuse(ctx context.Context,username string,addr netip.Addr) error{
	err := pgx.BeginFunc(ctx,s.pool,func(tx pgx.Tx) error{
		return appendAudit(ctx,tx,audit.Record{Event:audit.TokenReuse,Username:username,Addr:addr})
	})
	if err != nil{return fmt.Errorf("запись повтора в аудит: %w",err)}

	return nil
}

//записывает удачное действие в транзакции
//если не записано значит был откат
func addAudit(ctx context.Context,tx pgx.Tx,actor audit.Actor,event audit.Event,target string) error{
	err := appendAudit(ctx,tx,audit.Record{Event:event,Success:true,Username:actor.Username,Addr:actor.Addr,Target:target})
	if err != nil{return fmt.Errorf("запись действия в аудит: %w",err)}

	return nil
}

//дописывает запись в конец чейна
func appendAudit(ctx context.Context,tx pgx.Tx,record audit.Record) error{
	key,_ := tx.Conn().PgConn().CustomData()[auditKeyName].([]byte)
	if len(key) == 0{return errNoAuditKey}
	if _,err := tx.Exec(ctx,"SELECT pg_advisory_xact_lock($1)",auditQueue); err != nil{return err}

	var prev []byte
	err := tx.QueryRow(ctx,"SELECT now(), (SELECT mac FROM public.audit_log ORDER BY id DESC LIMIT 1)").Scan(&record.CreatedAt,&prev)
	if err != nil{return err}

	_,err = tx.Exec(ctx,`
		INSERT INTO public.audit_log (event, success, username, addr, target, mac)
		VALUES ($1, $2, NULLIF($3, ''), $4, NULLIF($5, ''), $6)
	`,string(record.Event),record.Success,record.Username,record.Addr,record.Target,record.MAC(key,prev))
	return err
}

//пустой ли аудит
func(s *AuditStore) Empty(ctx context.Context)(bool,error){
	var empty bool
	err := s.pool.QueryRow(ctx,"SELECT NOT EXISTS (SELECT 1 FROM public.audit_log)").Scan(&empty)
	if err != nil{return false,fmt.Errorf("проверка аудита: %w",err)}

	return empty,nil
}