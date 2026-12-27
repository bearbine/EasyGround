package postgres

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/audit"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/auth"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/hosts"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/users"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

//имя уникального ограничения из миграции 00005
//только его нарушение это занятое имя
//если что другие 23505 я не маскирую
const usernameUniqueConstraint = "users_username_key"

//читаем и создаем учетки через общий пул связи
type UserStore struct{pool *pgxpool.Pool}

//пул или транзакция
type queryRower interface{QueryRow(ctx context.Context,sql string, args ...any) pgx.Row}
//=========================================================
//использую уже открытый пул
func NewUserStore(pool *pgxpool.Pool) *UserStore{return &UserStore{pool:pool}}

//создаю учетку с готовым хешем пароля постоянного
func (s *UserStore) Create(ctx context.Context, username string, passwordHash string, role users.Role)(users.User,error){return create(ctx,s.pool,username,passwordHash,role,nil)}

//создаю учетку с готовым хешем пароля временного
//auth.TempPasswordTTL
func (s *UserStore) CreateTemporary(ctx context.Context,actor audit.Actor,username string,passwordHash string,role users.Role)(users.User,error){
	ttl := auth.TempPasswordTTL
	var user users.User
	err := pgx.BeginFunc(ctx,s.pool,func(tx pgx.Tx) error{
		var err error
		user,err = create(ctx,tx,username,passwordHash,role,&ttl)
		if err != nil{return err}

		return addAudit(ctx,tx,actor,audit.UserCreate,user.Username)
	})
	if err != nil{return users.User{},err}
	return user,nil
}
//ttl nil = срока нема, в базе будет null
func create(ctx context.Context,db queryRower,username string,passwordHash string,role users.Role,ttl *time.Duration)(users.User,error){
	username,err := users.NormalizeUsername(username)
	if err != nil{return users.User{},err}
	if _,err := users.ParseRole(string(role)); err != nil{return users.User{},err}
	// роль это строка, туда можно засунуть рута. проверка выше

	var user users.User
		err = db.QueryRow(ctx,`
		INSERT INTO public.users (username, password_hash, role, temp_password_until)
		VALUES ($1, $2, $3, now() + $4::interval)
		RETURNING id::text, username, role, created_at, disabled_at, temp_password_until
	`, username,passwordHash, string(role),ttl).Scan(&user.ID,&user.Username,&user.Role,&user.CreatedAt,&user.DisabledAt,&user.TempPasswordUntil)
	
	if pgErr,ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == "23505" && pgErr.ConstraintName == usernameUniqueConstraint{return users.User{}, users.ErrUsernameTaken}
	if err != nil {return users.User{},fmt.Errorf("создание юзера: %w",err)}

	return user,nil
}

//ищем учетку по имени для входа
//хеш отдаю отдельно(только для провреки пароля)
func (s *UserStore) GetCredentials(ctx context.Context, username string)(users.User,string,error){
	username,err := users.NormalizeUsername(username)
	if err != nil {return users.User{},"",err}

	var user users.User
	var passwordHash string
	err = s.pool.QueryRow(ctx,`
		SELECT id::text, username, role, created_at, disabled_at, temp_password_until, password_hash
		FROM public.users
		WHERE username = $1
	`,username).Scan(&user.ID,&user.Username, &user.Role,&user.CreatedAt,&user.DisabledAt,&user.TempPasswordUntil,&passwordHash)
	//отсутствие учетки отделяем от ошибки базы
	if errors.Is(err,pgx.ErrNoRows){return users.User{},"",users.ErrNotFound}
	if err != nil {return users.User{},"",fmt.Errorf("получение учетных данных: %w",err)}

	return user,passwordHash,nil
}

//все учетки по алфавиту,отключенные тоже
func (s*UserStore) List(ctx context.Context)([]users.User,error){
	rows,err := s.pool.Query(ctx,`
		SELECT id::text, username, role, created_at, disabled_at, temp_password_until
		FROM public.users
		ORDER BY username
	`)
	if err != nil{return nil,fmt.Errorf("запрос списка юзеров: %w",err)}
	
	result,err := pgx.CollectRows(rows,pgx.RowToStructByName[users.User])
	if err != nil{return nil,fmt.Errorf("чтение списка юзеров: %w",err)}
	
	return result,nil
}

//новый постоянный пароль
//закроет все сессии кроме той на ком вызвали
func (s *UserStore) ChangePassword(ctx context.Context,actor audit.Actor, oldHash,passwordHash string, accessHash []byte) error{
	err := pgx.BeginFunc(ctx,s.pool,func(tx pgx.Tx) error{
		result,err := tx.Exec(ctx,`
			UPDATE public.users
			SET password_hash = $2, temp_password_until = NULL
			WHERE id = $1::uuid AND password_hash = $3
		`,actor.ID,passwordHash,oldHash)
		if err != nil{return err}
		if result.RowsAffected() == 0{return auth.ErrInvalidLogin}

		_,err = tx.Exec(ctx,`
			UPDATE public.sessions
			SET closed_at = now()
			WHERE user_id = $1::uuid AND closed_at IS NULL
				AND id IS DISTINCT FROM (SELECT session_id FROM public.session_tokens WHERE hash = $2)
		`,actor.ID,accessHash)
		if err != nil{return err}
		return addAudit(ctx,tx,actor,audit.PasswordChange,actor.Username)
	})
	if err != nil{return fmt.Errorf("смена пароля: %w",err)}
	return nil
}

//админ отключает или включает другую учетку
//сессии закрываю в обе стороны
// после включение старые токены не должны ожить
func (s *UserStore) SetDisabled(ctx context.Context,actor audit.Actor,userID string,disabled bool) error{
	userID,err := hosts.NormalizeID(userID)
	if err != nil{return users.ErrNotFound}
	if userID == actor.ID{return users.ErrSelfDisable}

	err = pgx.BeginFunc(ctx,s.pool,func(tx pgx.Tx) error{
		//запираю обе учетки до конца транзакции
		//два админа отключают друг друга
		//второй подождет и увидит, что сам уже отключен
		rows,err := tx.Query(ctx,`
			SELECT id::text
			FROM public.users
			WHERE id = $1::uuid OR (id = $2::uuid AND disabled_at IS NULL)
			ORDER BY id
			FOR UPDATE
		`,userID,actor.ID)
		if err != nil{return err}
		ids,err := pgx.CollectRows(rows,pgx.RowTo[string])
		if err != nil{return err}
		if !slices.Contains(ids,actor.ID){return users.ErrActorDisabled}
		if !slices.Contains(ids,userID){return users.ErrNotFound}

		var username string
		err = tx.QueryRow(ctx,`
			UPDATE public.users
			SET disabled_at = CASE WHEN $2 THEN now() END
			WHERE id = $1::uuid AND (disabled_at IS NULL) = $2
			RETURNING username
		`,userID,disabled).Scan(&username)
		if errors.Is(err,pgx.ErrNoRows){return nil}
		if err != nil{return err}

		_,err = tx.Exec(ctx,`
			UPDATE public.sessions
			SET closed_at = now()
			WHERE user_id = $1::uuid AND closed_at IS NULL
		`,userID)
		if err != nil{return err}
		event := audit.UserEnable
		if disabled{event = audit.UserDisable}
		return addAudit(ctx,tx,actor,event,username)
	})
	if err != nil{return fmt.Errorf("отключение юзера: %w",err)}
	return nil
}

//админ выдает темп пароль вместо забытого
//все сессии клосед
func (s *UserStore) ResetPassword(ctx context.Context,actor audit.Actor, userID string, passwordHash string) error{
	userID, err := hosts.NormalizeID(userID)
	if err != nil{return users.ErrNotFound}
	if userID == actor.ID{return users.ErrSelfReset}

	err = pgx.BeginFunc(ctx,s.pool,func(tx pgx.Tx) error{
		var username string
		err := tx.QueryRow(ctx,`
			UPDATE public.users
			SET password_hash = $2, temp_password_until = now() + $3::interval
			WHERE id = $1::uuid
			RETURNING username
		`,userID,passwordHash,auth.TempPasswordTTL).Scan(&username)
		if errors.Is(err,pgx.ErrNoRows){return users.ErrNotFound}
		if err != nil{return err}

		_,err = tx.Exec(ctx,`
			UPDATE public.sessions
			SET closed_at = now()
			WHERE user_id = $1::uuid AND closed_at IS NULL
		`,userID)
		if err != nil{return err}
		return addAudit(ctx,tx,actor,audit.PasswordReset,username)
	})
	if err != nil{return fmt.Errorf("сброс пароля: %w",err)}

	return nil
}