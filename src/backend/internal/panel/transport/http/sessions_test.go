package httptransport

import(
	"context"
)

//что попросили сохранить
type sessionRecord struct{
	userID string
	accessHash []byte
	refreshHash []byte
}
//вместо базы
type fakeSessionStore struct{
	created []sessionRecord
	err error
}

//=====================================================

//запомнит сессию или ретурним ошибку
func(s *fakeSessionStore) Create(ctx context.Context,userID string, accessHash,refreshHash []byte) error{
	if s.err != nil{return s.err}
	s.created = append(s.created,sessionRecord{userID,accessHash,refreshHash})
	
	return nil
}