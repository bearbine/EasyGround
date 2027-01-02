package httptransport

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/audit"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/auth"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/users"
)

//вместо базы
type fakeUserStore struct{
	list []users.User
	err error
	hash string 
	userID string
	accessHash []byte
	actorID string
	disabled bool
}

//запирашка админа
var tempKey,_ = auth.OneTimeKey()
var tempField = `"key":"`+base64.StdEncoding.EncodeToString(tempKey.PublicKey().Bytes())+`"`

func(s *fakeUserStore) List(ctx context.Context)([]users.User,error){return s.list,s.err}

func(s *fakeUserStore) CreateTemporary(ctx context.Context,actor audit.Actor,username string,passwordHash string,role users.Role)(users.User,error){
	if s.err != nil{return users.User{},s.err}
	s.hash = passwordHash

	return users.User{ID:"1",Username:username,Role:role},nil
}

func (s *fakeUserStore) ChangePassword(ctx context.Context,actor audit.Actor, oldHash,passwordHash string,accessHash []byte) error{
	if s.err != nil{return s.err}
	s.userID,s.hash,s.accessHash = actor.ID,passwordHash,accessHash
	return nil
}

func(s *fakeUserStore) SetDisabled(ctx context.Context,actor audit.Actor, userID string, disabled bool) error{
	if s.err != nil{return s.err}
	s.actorID,s.userID,s.disabled = actor.ID,userID,disabled
	return nil
}

func(s *fakeUserStore) ResetPassword(ctx context.Context,actor audit.Actor,userID string,passwordHash string) error{
	if s.err != nil{return s.err}
	s.actorID,s.userID,s.hash = actor.ID,userID,passwordHash
	return nil
}

//открываю темп пароль
func openTemp(t *testing.T,sealed string) string{
	t.Helper()
	device,err := auth.DeviceHash(&testDevice.PublicKey)
	if err != nil{t.Fatalf("отпечаток: %v",err)}
	password,err := auth.OpenPassword(tempKey,device,sealed)
	if err != nil{t.Fatalf("темповый пароль: %v",err)}

	return password
}

//======================================================================================

//список учеток
//че видит адм
func TestListUsers(t *testing.T){
	created := time.Date(2026,time.December,24,12,0,0,0,time.UTC)
	disabled := created.Add(time.Hour)
	tests := []struct{
		name string
		store fakeUserStore
		status int
		body string
	}{
		//активная и отключенная
		{"success",fakeUserStore{list:[]users.User{
			{ID:"1",Username:"admin",Role:users.RoleAdmin,CreatedAt:created},
			{ID:"2",Username:"friend",Role:users.RoleUser,CreatedAt:created,DisabledAt:&disabled},
		}},http.StatusOK,`[{"id":"1","username":"admin","role":"admin","created_at":"2026-12-24T12:00:00Z","disabled_at":null,"temp_password_until":null},{"id":"2","username":"friend","role":"user","created_at":"2026-12-24T12:00:00Z","disabled_at":"2026-12-24T13:00:00Z","temp_password_until":null}]`},
		//пустой список это [], а не null
		{"empty",fakeUserStore{},http.StatusOK,"[]"},
		//причина сбоя наружу не выходит
		{"store_error",fakeUserStore{err:errors.New("секрет базы")},http.StatusInternalServerError,"не удалось получить пользователей\n"},
	}
	for _,tt := range tests{
		t.Run(tt.name,func(t *testing.T){
			w := sendAdmin(Deps{Users:&tt.store},http.MethodGet,"/api/users","")
			if w.Code != tt.status{t.Fatalf("статус: %d, хотя %d",w.Code,tt.status)}
			if got := w.Body.String(); got != tt.body{t.Fatalf("ответ: %s, хотя %s",got,tt.body)}
		})
	}
}

//создаю пароль, в базу уходит хеш саме от него
func TestCreateUser(t *testing.T){
	store := &fakeUserStore{}
	w := sendAdmin(Deps{Users:store},http.MethodPost,"/api/users",`{"username":"max","role":"user",`+tempField+`}`)
	if w.Code != http.StatusCreated{t.Fatalf("статус: %d, хотя %d, ответ %s",w.Code,http.StatusCreated,w.Body)}
	if cache := w.Header().Get("Cache-Control"); cache != "no-store"{t.Fatalf("Cache-Control: %q, хотя no-store",cache)}

	var got createUserResponse
	if err := json.Unmarshal(w.Body.Bytes(),&got); err != nil{t.Fatalf("разбор ответа: %v",err)}
	got.Password = openTemp(t,got.Password)
	if got.User.Username != "max" || got.User.Role != users.RoleUser{t.Fatalf("учетка: %+v, хотя max и user",got.User)}
	if err := auth.ValidatePassword(got.Password); err != nil{t.Fatalf("временный пароль не проходит наши же правила: %v",err)}
	ok,err := auth.VerifyPassword(got.Password,store.hash)
	if err != nil || !ok{t.Fatalf("хеш в базе не от этого пароля: %t, %v",ok,err)}
}

//отказы при создании
func TestCreateUserFailure(t *testing.T){
	tests := []struct{
		name string
		err error
		status int
		body string
	}{
		//плохое имя или роль: админ может исправить
		{"username",users.ErrInvalidUsername,http.StatusBadRequest,users.ErrInvalidUsername.Error()+"\n"},
		{"role",users.ErrInvalidRole,http.StatusBadRequest,users.ErrInvalidRole.Error()+"\n"},
		//такой уже есть
		{"taken",users.ErrUsernameTaken,http.StatusConflict,users.ErrUsernameTaken.Error()+"\n"},
		//причина сбоя наружу не выходит
		{"store_error",errors.New("секрет базы"),http.StatusInternalServerError,"не удалось создать пользователя\n"},
	}
	for _,tt := range tests{
		t.Run(tt.name,func(t *testing.T){
			w := sendAdmin(Deps{Users:&fakeUserStore{err:tt.err}},http.MethodPost,"/api/users",`{"username":"max","role":"user",`+tempField+`}`)
			if w.Code != tt.status{t.Fatalf("статус: %d, хотя %d",w.Code,tt.status)}
			if got := w.Body.String(); got != tt.body{t.Fatalf("ответ %q, хотя %q",got,tt.body)}
		})
	}
}

//отключение и включение
func TestSetUserDisabled(t *testing.T){
	tests := []struct{
		name string
		action string
		err error
		status int
		body string
	}{
		//успех, тела у ответа нет
		{"disable","disable",nil,http.StatusNoContent,""},
		{"enable","enable",nil,http.StatusNoContent,""},
		//себя нельзя
		{"self","disable",users.ErrSelfDisable,http.StatusConflict,users.ErrSelfDisable.Error()+"\n"},
		//такого юзера нет
		{"not_found","disable",users.ErrNotFound,http.StatusNotFound,users.ErrNotFound.Error()+"\n"},
		//админа самого успели отключить
		{"actor_disabled","disable",users.ErrActorDisabled,http.StatusUnauthorized,"войдите заново\n"},
		//причина сбоя наружу не выходит
		{"store_error","disable",errors.New("секрет базы"),http.StatusInternalServerError,"не удалось изменить пользователя\n"},
	}
	for _,tt := range tests{
		t.Run(tt.name,func(t *testing.T){
			store := &fakeUserStore{err:tt.err}
			w := sendAdmin(Deps{Users:store},http.MethodPost,"/api/users/user-1/"+tt.action,"")
			if w.Code != tt.status{t.Fatalf("статус: %d, хотя %d",w.Code,tt.status)}
			if got := w.Body.String(); got != tt.body{t.Fatalf("ответ %q, хотя %q",got,tt.body)}
			if tt.err != nil{return}
			if store.actorID != "admin-1" || store.userID != "user-1" || store.disabled != (tt.action == "disable"){t.Fatalf("админ %q, юзер %q, отключить %t",store.actorID,store.userID,store.disabled)}
		})
	}
}

//сброс пароля
func TestResetPassword(t *testing.T){
	store := &fakeUserStore{}
	w := sendAdmin(Deps{Users:store},http.MethodPost,"/api/users/user-1/password",`{`+tempField+`}`)
	if w.Code != http.StatusOK{t.Fatalf("статус: %d, хотя %d, ответ %s",w.Code,http.StatusOK,w.Body)}
	if cache := w.Header().Get("Cache-Control"); cache != "no-store"{t.Fatalf("Cache-Control: %q, хотя no-store",cache)}
	if store.actorID != "admin-1" || store.userID != "user-1"{t.Fatalf("админ %q, юзер %q",store.actorID,store.userID)}

	var got resetPasswordResponse
	if err := json.Unmarshal(w.Body.Bytes(),&got); err != nil{t.Fatalf("разбор ответа: %v",err)}
	got.Password = openTemp(t,got.Password)
	if ok,err := auth.VerifyPassword(got.Password,store.hash); err != nil || !ok{t.Fatalf("хеш в базе не от этого пароля: %t, %v",ok,err)}
}

//отказы при сбросе
func TestResetPasswordFailure(t *testing.T){
	tests := []struct{
		name string
		err error
		status int
		body string
	}{
	//такого юзера нет
		{"not_found",users.ErrNotFound,http.StatusNotFound,users.ErrNotFound.Error()+"\n"},
		//свой пароль только через смену
		{"self",users.ErrSelfReset,http.StatusConflict,users.ErrSelfReset.Error()+"\n"},
		//причина сбоя наружу не выходит
		{"store_error",errors.New("секрет базы"),http.StatusInternalServerError,"не удалось сбросить пароль\n"},
	}
	for _,tt := range tests{
		t.Run(tt.name,func(t *testing.T){
			w := sendAdmin(Deps{Users:&fakeUserStore{err:tt.err}},http.MethodPost,"/api/users/user-1/password",`{`+tempField+`}`)
			if w.Code != tt.status{t.Fatalf("статус: %d, хотя %d",w.Code,tt.status)}
			if got := w.Body.String(); got != tt.body{t.Fatalf("ответ %q, хотя %q",got,tt.body)}
		})
	}
}

//без ключа пароль не меняю
func TestResetPasswordWithoutKey(t *testing.T){
	store := &fakeUserStore{}
	w := sendAdmin(Deps{Users:store},http.MethodPost,"/api/users/user-1/password","{}")
	if w.Code != http.StatusBadRequest || store.hash != ""{t.Fatalf("статус %d, хеш %q",w.Code,store.hash)}
}