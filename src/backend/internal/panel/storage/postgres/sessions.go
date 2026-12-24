package postgres

import(
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/auth"
)

//хранит сессии через общий пул связи
type SessionStore struct{pool *pgxpool.Pool}
//юзаю уже открытый пул
func NewSessionStore(pool *pgxpool.Pool) *SessionStore{return &SessionStore{pool:pool}}

//======================================================================

//создает сессию и два токена
//по правилу все три либо ни одного в транзакции
func (s *SessionStore) Create(ctx context.Context,userID string, accessHash,refreshHash []byte) error{
	err := pgx.BeginFunc(ctx,s.pool,func(tx pgx.Tx) error{
		var sessionID string
		err := tx.QueryRow(ctx,`
			INSERT INTO public.sessions (user_id, expires_at)
			VALUES ($1::uuid, now() + $2::interval)
			RETURNING id::text
		`,userID,auth.SessionTTL).Scan(&sessionID)
		if err != nil{return err}

		return addTokens(ctx,tx,sessionID,accessHash,refreshHash)
	})

	if err != nil {return fmt.Errorf("создание сессии: %w",err)}
	return nil
}

//добавляет в сессию токены: короткий и длинный
func addTokens(ctx context.Context,tx pgx.Tx, sessionID string, accessHash,refreshHash []byte) error{
	add := func(hash []byte, kind string, ttl time.Duration) error{
		_,err := tx.Exec(ctx,`
			INSERT INTO public.session_tokens (hash, session_id, kind, expires_at)
			VALUES ($1, $2::uuid, $3, now() + $4::interval)
		`,hash,sessionID,kind,ttl)

		return err
	}
	if err := add(accessHash,"access",auth.AccessTTL); err != nil{return err}
	return add(refreshHash,"refresh",auth.RefreshTTL)
}