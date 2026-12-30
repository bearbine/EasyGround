package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/audit"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/hosts"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/servers"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/users"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

//сервер в базе
type ServerStore struct{pool *pgxpool.Pool}

//какой ивент запись в аудит
var wantedEvents = map[servers.Wanted]audit.Event{
	servers.WantRunning:audit.ServerStart,
	servers.WantStopped:audit.ServerStop,
	servers.WantDeleted:audit.ServerDelete,
	servers.WantRestart:audit.ServerRestart,
}

//юзаю открытый пул
func NewServerStore(pool *pgxpool.Pool) *ServerStore{return &ServerStore{pool:pool}}

//сервера для вотчера
func (s *ServerStore) All(ctx context.Context)([]servers.Server,error){return s.find(ctx,users.User{ID:"00000000-0000-0000-0000-000000000000",Role:users.RoleAdmin},"")}

//важно
//админ видит все
//юзер только его
func (s *ServerStore) List(ctx context.Context,viewer users.User)([]servers.Server,error){return s.find(ctx,viewer,"")}

//======================================================

//создает сервер
func( s *ServerStore) Create(ctx context.Context,actor audit.Actor,name,ownerID,hostID string,spec servers.Spec)(string,error){
	name,err := hosts.NormalizeName(name)
	if err != nil{return "",servers.ErrInvalidName}
	if ownerID,err = hosts.NormalizeID(ownerID); err != nil{return "",servers.ErrNoOwner}
	if hostID,err = hosts.NormalizeID(hostID); err != nil{return "",servers.ErrNoHost}
	if err := spec.Validate(); err != nil{return "",err}

	var id string
	err = pgx.BeginFunc(ctx,s.pool,func(tx pgx.Tx) error{
		tag,err := tx.Exec(ctx,"SELECT 1 FROM public.hosts WHERE id = $1::uuid FOR UPDATE",hostID)
		if err != nil{return err}
		if tag.RowsAffected() == 0{return servers.ErrNoHost}

		err = tx.QueryRow(ctx,`
			INSERT INTO public.servers (name, owner_id, host_id, port, jar, java, memory, cores)
			SELECT $1, $2::uuid, $3::uuid, min(port), $4, $5, $6, $7
			FROM generate_series(25565, 25664) AS port
			WHERE port NOT IN (SELECT port FROM public.servers WHERE host_id = $3::uuid)
			RETURNING id::text
		`,name,ownerID,hostID,spec.Jar,spec.Java,spec.Memory,spec.Cores).Scan(&id)
		if err != nil{return err}
		return addAudit(ctx,tx,actor,audit.ServerCreate,name)
	})
	if pgErr,ok := errors.AsType[*pgconn.PgError](err); ok{
		if pgErr.ConstraintName == "servers_owner_id_fkey"{return "",servers.ErrNoOwner}
		if pgErr.Code == "23502" && pgErr.ColumnName == "port"{return "",servers.ErrNoPort}//свободных не нашлось
	}
	if err != nil{return "",fmt.Errorf("создание сервера: %w",err)}

	return id,nil
}

//получение сервера по ид
//недоступен = нету
func (s *ServerStore) Get(ctx context.Context,viewer users.User,id string)(servers.Server,error){
	id,err := hosts.NormalizeID(id)
	if err != nil{return servers.Server{},servers.ErrNotFound}
	found,err := s.find(ctx,viewer,id)
	if err != nil{return servers.Server{},err}
	if len(found) == 0{return servers.Server{},servers.ErrNotFound}

	return found[0],nil
}

//все права на просмотр тут
func (s *ServerStore) find(ctx context.Context,viewer users.User,id string)([]servers.Server,error){
	rows,err := s.pool.Query(ctx,`
		SELECT s.id::text, s.name, s.owner_id::text, u.username AS owner, s.host_id::text, h.name AS host,
			s.port, s.jar, s.java, s.memory, s.cores, s.wanted, s.created_at
		FROM public.servers s
		JOIN public.users u ON u.id = s.owner_id
		JOIN public.hosts h ON h.id = s.host_id
		WHERE (s.owner_id = $1::uuid OR $2) AND ($3 = '' OR s.id::text = $3)
		ORDER BY s.created_at, s.id
	`,viewer.ID,viewer.Role == users.RoleAdmin,id)

	if err != nil {return nil,fmt.Errorf("запрос серверов: %w",err)}
	found,err := pgx.CollectRows(rows,pgx.RowToStructByName[servers.Server])
	if err != nil {return nil,fmt.Errorf("чтение серверов: %w",err)}

	return found,nil
}

//чего хочу
func (s *ServerStore) SetWanted(ctx context.Context,actor audit.Actor,viewer users.User,id string,wanted servers.Wanted) error{
	id,err := hosts.NormalizeID(id)
	if err != nil{return servers.ErrNotFound}
	err = pgx.BeginFunc(ctx,s.pool,func(tx pgx.Tx) error{
		var name string
		err := tx.QueryRow(ctx,`
			UPDATE public.servers
			SET wanted = $4
			WHERE id = $1::uuid AND (owner_id = $2::uuid OR $3) AND wanted <> 'deleted'
			RETURNING name
		`,id,viewer.ID,viewer.Role == users.RoleAdmin,string(wanted)).Scan(&name)
		if errors.Is(err,pgx.ErrNoRows){return servers.ErrNotFound}
		if err != nil{return err}

		return addAudit(ctx,tx,actor,wantedEvents[wanted],name)
	})
	if err != nil{return fmt.Errorf("смена состояния сервера: %w",err)}

	return nil
}

//стирка сервера с базы
//ТОЛЬКО когда раннер уже стер
func (s *ServerStore) Remove(ctx context.Context,id string) error{
	if _,err := s.pool.Exec(ctx,"DELETE FROM public.servers WHERE id = $1::uuid AND wanted = 'deleted'",id); err != nil{return fmt.Errorf("удаление сервера: %w",err)}

	return nil
}

//записываю в аудит кто что сделал с сервером
func (s *ServerStore) AddAction(ctx context.Context,actor audit.Actor,viewer users.User,id string,event audit.Event,what string)(servers.Server,error){
	server,err := s.Get(ctx,viewer,id)
	if err != nil{return servers.Server{},err}
	err = pgx.BeginFunc(ctx,s.pool,func(tx pgx.Tx) error{return addAudit(ctx,tx,actor,event,server.Name+": "+what)})
	if err != nil{return servers.Server{},fmt.Errorf("запись действия: %w",err)}

	return server,nil
}

//новые настройки
func (s *ServerStore) SetSettings(ctx context.Context,actor audit.Actor,id,name string,spec servers.Spec) error{
	id,err := hosts.NormalizeID(id)
	if err != nil{return servers.ErrNotFound}
	if name,err = hosts.NormalizeName(name); err != nil{return servers.ErrInvalidName}
	if err := spec.Validate(); err != nil{return err}

	err = pgx.BeginFunc(ctx,s.pool,func(tx pgx.Tx) error{
		var oldName string
		var old servers.Spec
		err := tx.QueryRow(ctx,`
			UPDATE public.servers
			SET name = $2, jar = $3, java = $4, memory = $5, cores = $6
			WHERE id = $1::uuid AND wanted <> 'deleted'
			RETURNING old.name, old.jar, old.java, old.memory, old.cores
		`,id,name,spec.Jar,spec.Java,spec.Memory,spec.Cores).Scan(&oldName,&old.Jar,&old.Java,&old.Memory,&old.Cores)
		if errors.Is(err,pgx.ErrNoRows){return servers.ErrNotFound}
		if err != nil{return err}

		return addAudit(ctx,tx,actor,audit.ServerSettings,oldName+": "+old.Text()+" -> "+name+": "+spec.Text())
	})
	if err != nil{return fmt.Errorf("смена настроек сервера: %w",err)}

	return nil
}

//рестартнут
func (s *ServerStore) Restarted(ctx context.Context,id string) error{
	if _,err := s.pool.Exec(ctx,"UPDATE public.servers SET wanted = 'running' WHERE id = $1::uuid AND wanted = 'restarting'",id); err != nil{return fmt.Errorf("перезапуск сервера: %w",err)}

	return nil
}