package postgres

import(
	"context"
	"fmt"
	"time"
	"errors"
	"net/netip"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/auth"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/users"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/audit"
)

//хранит сессии через общий пул связи
type SessionStore struct{pool *pgxpool.Pool}
//юзаю уже открытый пул
func NewSessionStore(pool *pgxpool.Pool) *SessionStore{return &SessionStore{pool:pool}}

//======================================================================

//создает сессию и два токена
//по правилу все три либо ни одного в транзакции
func (s *SessionStore) Create(ctx context.Context, userID,passwordHash string, keyHash,accessHash,refreshHash []byte) error{
	err := pgx.BeginFunc(ctx,s.pool,func(tx pgx.Tx) error{
		var sessionID string
		err := tx.QueryRow(ctx,`
			INSERT INTO public.sessions (user_id, expires_at, key_hash)
			SELECT id, now() + $2::interval, $3
			FROM public.users
			WHERE id = $1::uuid AND password_hash = $4
			FOR SHARE
			RETURNING id::text
		`,userID,auth.SessionTTL,keyHash,passwordHash).Scan(&sessionID)
		if errors.Is(err,pgx.ErrNoRows){return auth.ErrInvalidLogin}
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

//ищет юзера по хешу короткого токена
//отказ на ErrInvalidToken
func (s *SessionStore) FindUser(ctx context.Context, accessHash[]byte)(users.User,error){
	var user users.User
	err := s.pool.QueryRow(ctx,`
		SELECT u.id::text, u.username, u.role, u.created_at, u.disabled_at, u.temp_password_until
		FROM public.session_tokens t
		JOIN public.sessions s ON s.id = t.session_id
		JOIN public.users u ON u.id = s.user_id
		WHERE t.hash = $1 AND t.kind = 'access'
			AND t.expires_at > now() 
			AND s.expires_at > now() AND s.closed_at IS NULL
			AND u.disabled_at IS NULL
	`,accessHash).Scan(&user.ID,&user.Username,&user.Role,&user.CreatedAt,&user.DisabledAt,&user.TempPasswordUntil)
	if errors.Is(err,pgx.ErrNoRows){return users.User{},auth.ErrInvalidToken}
	if err != nil{return users.User{},fmt.Errorf("поиск по токену: %w",err)}

	return user,nil
}

//рефрешим длинный токен на новую пару и ретурним юзеру
//старый помечаем юзаным презом
func (s *SessionStore) Refresh(ctx context.Context, oldHash,accessHash,refreshHash []byte)(users.User,error){
	var user users.User
	err := pgx.BeginFunc(ctx,s.pool,func(tx pgx.Tx) error{
		var sessionID string
		err := tx.QueryRow(ctx,`
			UPDATE public.session_tokens t
			SET used_at = now()
			FROM public.sessions s
			JOIN public.users u ON u.id = s.user_id
			WHERE t.hash = $1
				AND t.kind = 'refresh'
				AND s.id = t.session_id
				AND t.used_at IS NULL
				AND t.expires_at > now()
				AND s.expires_at > now()
				AND s.closed_at IS NULL
				AND u.disabled_at IS NULL
			RETURNING s.id::text, u.id::text, u.username, u.role, u.created_at, u.disabled_at
		`,oldHash).Scan(&sessionID,&user.ID,&user.Username,&user.Role,&user.CreatedAt,&user.DisabledAt)

		if err != nil{return err}
		return addTokens(ctx,tx,sessionID,accessHash,refreshHash)
	})
	if errors.Is(err,pgx.ErrNoRows){return s.closeReused(ctx,oldHash)}
	if err != nil{return users.User{},fmt.Errorf("обновление сессии: %w",err)}
	
	return user,nil
}

//проверяем ли не повтор, если повтор то закрываем
//против кражи
func (s *SessionStore) closeReused(ctx context.Context,hash []byte)(users.User,error){
	var user users.User
	err := s.pool.QueryRow(ctx,`
		UPDATE public.sessions s
		SET closed_at = now()
		FROM public.session_tokens t, public.users u
		WHERE t.hash = $1
			AND t.kind = 'refresh'
			AND t.used_at IS NOT NULL
			AND s.id = t.session_id
			AND s.closed_at IS NULL
			AND u.id = s.user_id
		RETURNING u.id::text, u.username, u.role, u.created_at, u.disabled_at
	`,hash).Scan(&user.ID,&user.Username,&user.Role,&user.CreatedAt,&user.DisabledAt)
	if errors.Is(err,pgx.ErrNoRows){return users.User{},auth.ErrInvalidToken}
	if err != nil{return users.User{},fmt.Errorf("закрытие сессии: %w",err)}
	
	return user,auth.ErrTokenReused
}

//закрываю сессию по хешу ее короткого
//еслим что без срока
func(s *SessionStore) Close(ctx context.Context,accessHash []byte) error{
	_,err := s.pool.Exec(ctx,`
		UPDATE public.sessions s
		SET closed_at = now()
		FROM public.session_tokens t
		WHERE t.hash = $1
			AND t.kind = 'access'
			AND s.id = t.session_id
			AND s.closed_at IS NULL
	`,accessHash)
	if err != nil{return fmt.Errorf("выход: %w",err)}
	return nil
}

//удаляю закрытые и просроченные
func (s *SessionStore) DeleteEnded(ctx context.Context)(int64,error){
	result,err := s.pool.Exec(ctx,`
		DELETE FROM public.sessions
		WHERE closed_at IS NOT NULL OR expires_at <= now()
	`)
	if err != nil{return 0,fmt.Errorf("чистка сессий: %w",err)}
	
	return result.RowsAffected(),nil
}

//какому девайсу выдан токен и чей он
func (s *SessionStore) FindKey(ctx context.Context,tokenHash []byte)([]byte,string,error){
	var keyHash []byte
	var username string

	err := s.pool.QueryRow(ctx,`
		SELECT s.key_hash, u.username
		FROM public.session_tokens t
		JOIN public.sessions s ON s.id = t.session_id
		JOIN public.users u ON u.id = s.user_id
		WHERE t.hash = $1
	`,tokenHash).Scan(&keyHash,&username)
	if errors.Is(err,pgx.ErrNoRows){return nil,"",auth.ErrInvalidToken}
	if err != nil{return nil,"",fmt.Errorf("поиск ключа девайса: %w",err)}

	return keyHash,username,nil
}

//пишет в аудит кражу токен
func (s *SessionStore) AddTokenStolen(ctx context.Context,tokenHash []byte,username string,addr netip.Addr) error{
	err := pgx.BeginFunc(ctx,s.pool,func(tx pgx.Tx) error{
		result,err := tx.Exec(ctx,`
			UPDATE public.sessions s
			SET stolen_at = now()
			FROM public.session_tokens t
			WHERE t.hash = $1
				AND s.id = t.session_id
				AND (s.stolen_at IS NULL OR s.stolen_at < now() - interval '1 hour')
		`,tokenHash)
		if err != nil || result.RowsAffected() == 0{return err}

		return appendAudit(ctx,tx,audit.Record{Event:audit.TokenStolen,Username:username,Addr:addr})
	})
	if err != nil {return fmt.Errorf("запись кражи в аудит: %w",err)}

	return nil
}