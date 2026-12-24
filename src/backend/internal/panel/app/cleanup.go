package app

import(
	"context"
	"log/slog"
	"time"
)

//как часто чистим
const cleanupEvery = 24*time.Hour

//удаляем старые сессии
//postgres.SessionStore
type sessionCleaner interface{DeleteEnded(ctx context.Context)(int64,error)}

//=====================================

//чистка
//сбой в логах, панель из за нее падать не должна
func cleanSessions(ctx context.Context,sessions sessionCleaner,logger *slog.Logger){
	ticker := time.NewTicker(cleanupEvery)
	defer ticker.Stop()

	for{
		cleanupCtx,cancel := context.WithTimeout(ctx,time.Minute)
		deleted,err := sessions.DeleteEnded(cleanupCtx)
		cancel()
		if ctx.Err() != nil{return}//панель останавливают, это не сбой
		if err != nil{logger.Error("чистка сессий","error",err)}else{logger.Info("чистка сессий","deleted",deleted)}

		select{
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}