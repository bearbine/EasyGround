package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/bearbine/EasyGround/src/backend/internal/keeper"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/audit"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/config"
	"github.com/bearbine/EasyGround/src/backend/internal/panel/storage/postgres"
)

//проверка аудита
//код 0 = все норм
//код 1 = подделан или просто тупо не удалось проверить
func runCheckAudit() int{
	fail := func(err error) int{
		fmt.Fprintln(os.Stderr,err)
		return 1
	}

	cfg,err := config.Load()
	if err != nil{return fail(err)}

	ctx,cancel := context.WithTimeout(context.Background(),5*time.Minute)
	defer cancel()

	pool,err := postgres.Open(ctx,cfg.DatabaseURL,keeper.NewClient(cfg.KeeperSocket,os.Getuid()))
	if err != nil{return fail(err)}
	defer pool.Close()

	last,err :=
	postgres.NewAuditStore(pool).Check(ctx,audit.Point{})
	if err != nil{return fail(err)}

	fmt.Fprintf(os.Stderr,"аудит цел, последняя запись: %d\n",last.ID)
	return 0
}