package postgres

import(
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/users"
)

//имя уникального ограничения из миграции 00005
//только его нарушение это занятое имя
//если что другие 23505 я не маскирую
const usernameUniqueConstraint = "users_username_key"

//читаем и создаем учетки через общий пул связи
type UserStore struct{pool *pgxpool.Pool}
//=========================================================
//использую уже открытый пул
func NewUserStore(pool *pgxpool.Pool) *UserStore{return &UserStore{pool:pool}}

//создаю учетку с готовым хешем пароля
func (s *UserStore) Create(ctx context.Context, username string, passwordHash string, role users.Role)(users.User,error){
	username,err := users.NormalizeUsername(username)
	if err != nil{return users.User{},err}
	if _,err := users.ParseRole(string(role)); err != nil{return users.User{},err}
	// роль это строка, туда можно засунуть рута. проверка выше

	var user users.User
	err = s.pool.QueryRow(ctx,`
		INSERT INTO public.users (username, password_hash, role)
		VALUES ($1, $2, $3)
		RETURNING id::text, username, role, created_at, disabled_at
	`, username,passwordHash, string(role)).Scan(&user.ID,&user.Username,&user.Role,&user.CreatedAt,&user.DisabledAt)
	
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
		SELECT id::text, username, role, created_at, disabled_at, password_hash
		FROM public.users
		WHERE username = $1
	`,username).Scan(&user.ID,&user.Username, &user.Role,&user.CreatedAt,&user.DisabledAt,&passwordHash)
	//отсутствие учетки отделяем от ошибки базы
	if errors.Is(err,pgx.ErrNoRows){return users.User{},"",users.ErrNotFound}
	if err != nil {return users.User{},"",fmt.Errorf("получение учетных данных: %w",err)}

	return user,passwordHash,nil
}

//все учетки по алфавиту,отключенные тоже
func (s*UserStore) List(ctx context.Context)([]users.User,error){
	rows,err := s.pool.Query(ctx,`
		SELECT id::text, username, role, created_at, disabled_at
		FROM public.users
		ORDER BY username
	`)
	if err != nil{return nil,fmt.Errorf("запрос списка юзеров: %w",err)}
	
	result,err := pgx.CollectRows(rows,pgx.RowToStructByName[users.User])
	if err != nil{return nil,fmt.Errorf("чтение списка юзеров: %w",err)}
	
	return result,nil
}
