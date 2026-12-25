package app

import(
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/audit"	
)

//новые записи раз в минуту, весь аудит раз в сутки
const guardEvery = time.Minute
const guardFullEvery = 24*time.Hour

//проверка цепочки
type auditChecker interface{Check(ctx context.Context,from audit.Point)(audit.Point,error)}

//=============================================

//сторож
func guardAudit(ctx context.Context,store auditChecker,checkpoint string,logger *slog.Logger){
	ticker := time.NewTicker(guardEvery)
	defer ticker.Stop()

	var fullAt time.Time//последний раз сошелся аудит в
	for{
		full := time.Since(fullAt) >= guardFullEvery
		last,err := checkAudit(ctx,store,checkpoint,full)
		if ctx.Err() != nil{return}

		switch{
		case errors.Is(err,audit.ErrBroken):
			logger.Error("аудит не сошелся","error",err)
		case err != nil:
			logger.Error("аудит не проверен","error",err)
		case full:
			fullAt = time.Now()
			logger.Info("аудит проверен","last",last.ID)
		}

		select{
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

//проверка, если ок то сдвигаю чекпоинт
func checkAudit(ctx context.Context,store auditChecker,checkpoint string,full bool)(audit.Point,error){
	ctx,cancel := context.WithTimeout(ctx,5*time.Minute)
	defer cancel()

	from,err := audit.LoadCheckpoint(checkpoint)
	if err != nil{return audit.Point{},err}
	last,err := store.Check(ctx,from)
	if err != nil{return audit.Point{},err}
	if full{if _,err := store.Check(ctx,audit.Point{}); err != nil{return audit.Point{},err}}
	if last.ID == from.ID{return last,nil}

	return last,audit.SaveCheckpoint(checkpoint,last)
}