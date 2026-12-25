package postgres

import(
	"context"
	"fmt"
	"net/netip"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/audit"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/users"
	
)

//пишет журнал через общий пул связи
type AuditStore struct{pool *pgxpool.Pool}
//использую уже открытый пул
func NewAuditStore(pool *pgxpool.Pool) *AuditStore{return &AuditStore{pool:pool}}

//========================

//записывает одну попытку входа
//нейм берем из таблицы юзеров, для нейма которого нет null
func(s *AuditStore) AddLogin(ctx context.Context,username string,addr netip.Addr, success bool) error{
	normalized,err := users.NormalizeUsername(username)
	if err != nil{normalized = ""}
	_,err = s.pool.Exec(ctx,`
		INSERT INTO public.audit_log (event, success, username, addr)
		VALUES ('login', $1, (SELECT username FROM public.users WHERE username = $2), $3)
	`,success,normalized,addr)
	if err != nil{return fmt.Errorf("запись входа в аудит: %w",err)}
	
	return nil
}

//записывает повтор длинного токена
func(s *AuditStore) AddTokenReuse(ctx context.Context,username string,addr netip.Addr) error{
	_,err := s.pool.Exec(ctx,`
		INSERT INTO public.audit_log (event, success, username, addr)
		VALUES ('token_reuse', false, $1, $2)
	`,username,addr)
	if err != nil{return fmt.Errorf("запись повтора в аудит: %w",err)}

	return nil
}

//записывает удачное действие в транзакции
//если не записано значит был откат
func addAudit(ctx context.Context,tx pgx.Tx,actor audit.Actor,event audit.Event,target string) error{
	_,err := tx.Exec(ctx,`
		INSERT INTO public.audit_log (event, success, username, addr, target)
		VALUES ($1, true, $2, $3, $4)
	`,string(event),actor.Username,actor.Addr,target)
	if err != nil{return fmt.Errorf("запись действия в аудит: %w",err)}

	return nil
}