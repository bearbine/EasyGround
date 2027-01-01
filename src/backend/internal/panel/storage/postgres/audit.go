package postgres

import(
	"context"
	"fmt"
	"net/netip"
	"errors"
	"crypto/hmac"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/audit"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/users"
	
)

//пишет аудит через общий пул связи
type AuditStore struct{pool *pgxpool.Pool}
//использую уже открытый пул
func NewAuditStore(pool *pgxpool.Pool) *AuditStore{return &AuditStore{pool:pool}}

//кто подписывает аудит, ключ у него
//keeper.Client
type AuditSigner interface{
	Sign(ctx context.Context,record audit.Record,prev []byte)([]byte,error)
	Check(ctx context.Context,record audit.Record,prev,mac []byte)(bool,error)
}
//================================================
const auditSignerName = "easyground_audit_signer"//лежит тут кто подписывает
const auditQueue = 1202//номер очереди на запись, число любое может быть. ГЛАВНОЕ ТОЛЬКО ОДНО

var errNoAuditSigner = errors.New("аудит некому подписать")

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
	signer,_ := tx.Conn().PgConn().CustomData()[auditSignerName].(AuditSigner)
	if signer == nil{return errNoAuditSigner}
	if _,err := tx.Exec(ctx,"SELECT pg_advisory_xact_lock($1)",auditQueue); err != nil{return err}

	var prev []byte
	err := tx.QueryRow(ctx,"SELECT now(), (SELECT mac FROM public.audit_log ORDER BY id DESC LIMIT 1)").Scan(&record.CreatedAt,&prev)
	if err != nil{return err}
	mac,err := signer.Sign(ctx,record,prev)
	if err != nil{return err}

	_,err = tx.Exec(ctx,`
		INSERT INTO public.audit_log (event, success, username, addr, target, mac)
		VALUES ($1, $2, NULLIF($3, ''), $4, NULLIF($5, ''), $6)
	`,string(record.Event),record.Success,record.Username,record.Addr,record.Target,mac)
	return err
}

//пустой ли аудит
func(s *AuditStore) Empty(ctx context.Context)(bool,error){
	var empty bool
	err := s.pool.QueryRow(ctx,"SELECT NOT EXISTS (SELECT 1 FROM public.audit_log)").Scan(&empty)
	if err != nil{return false,fmt.Errorf("проверка аудита: %w",err)}

	return empty,nil
}

//идет по чейну от и до конца, ретурнит ласт место
//audit.ErrBroken
func(s *AuditStore) Check(ctx context.Context,from audit.Point)(audit.Point,error){
	last := from
	err := pgx.BeginFunc(ctx,s.pool,func(tx pgx.Tx) error{
		signer,_ := tx.Conn().PgConn().CustomData()[auditSignerName].(AuditSigner)
		if signer == nil{return errNoAuditSigner}

		if from.ID != 0{
			var mac []byte
			err := tx.QueryRow(ctx,"SELECT mac FROM public.audit_log WHERE id = $1",from.ID).Scan(&mac)
			if err != nil && !errors.Is(err,pgx.ErrNoRows){return err}
			if !hmac.Equal(mac,from.MAC){return fmt.Errorf("%w: пропала запись %d",audit.ErrBroken,from.ID)}
		}

		rows,err := tx.Query(ctx,`
			SELECT id, created_at, event, success, COALESCE(username, ''), addr, COALESCE(target, ''), mac
			FROM public.audit_log
			WHERE id > $1
			ORDER BY id
		`,from.ID)
		if err != nil{return err}

		var id int64
		var mac []byte
		var record audit.Record
		_,err = pgx.ForEachRow(rows,[]any{&id,&record.CreatedAt,&record.Event,&record.Success,&record.Username,&record.Addr,&record.Target,&mac},func() error{
			ok,err := signer.Check(ctx,record,last.MAC,mac)
			if err != nil{return err}
			if !ok{return fmt.Errorf("%w: не сходится запись %d",audit.ErrBroken,id)}
			last = audit.Point{ID:id,MAC:mac}
			return nil
		})
		return err
	})
	if err != nil{return audit.Point{},fmt.Errorf("проверка аудита: %w",err)}

	return last,nil
}

//записи аудита по страницам
func(s *AuditStore) List(ctx context.Context,limit int,offset int)([]audit.Entry,error){
	rows,err := s.pool.Query(ctx,`
		SELECT id, created_at, event, success, COALESCE(username, ''), addr, COALESCE(target, '')
		FROM public.audit_log
		ORDER BY id DESC
		LIMIT $1 OFFSET $2
	`,limit,offset)
	if err != nil{return nil,fmt.Errorf("запрос аудита: %w",err)}

	list,err := pgx.CollectRows(rows,func(row pgx.CollectableRow)(audit.Entry,error){
		var entry audit.Entry
		err := row.Scan(&entry.ID,&entry.CreatedAt,&entry.Event,&entry.Success,&entry.Username,&entry.Addr,&entry.Target)
		return entry,err
	})
	if err != nil{return nil,fmt.Errorf("чтение аудита: %w",err)}

	return list,nil

}