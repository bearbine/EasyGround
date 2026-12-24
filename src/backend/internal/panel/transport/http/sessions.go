package httptransport

import(
	"context"
)

//хранит сессии
//postgres.SessionStore
type SessionStore interface{Create(ctx context.Context,userID string, accessHash,refreshHash []byte) error}
