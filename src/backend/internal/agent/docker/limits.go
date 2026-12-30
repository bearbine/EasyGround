package docker

import(
	"context"
	"fmt"
	"net/url"
	"os/exec"
	"slices"
	"strconv"
	"strings"

	"github.com/bearbine/EasyGround/src/backend/internal/agent/rules"
)

//замок на все вместе
const lockName = "easyground-servers.slice"

//====================================================================

//ставлю замок от линукса
func setLock(ctx context.Context,memory int) error{
	text,err := exec.CommandContext(ctx,"systemctl","--user","set-property","--runtime",lockName,fmt.Sprintf("MemoryMax=%dG",memory),"MemorySwapMax=0").CombinedOutput() //#nosec G204
	//НЕ УДАЛЯТЬ А ТО НАХУЙ ПОЛОЖЕШЬ CI
	if err != nil {return fmt.Errorf("замок на память: %w: %s",err,strings.TrimSpace(string(text)))}

	return nil
}

//фрешу правила
//читаю
//если сломали файл то живу по прошлому
func (r *Runner) fresh() rules.Rules{
	rule,err := rules.Load(r.rulesPath)
	r.rulesMu.Lock()
	defer r.rulesMu.Unlock()
	if err != nil {r.logger.Warn("живу по старому","error",err); return r.rules}
	r.rules = rule

	return rule
}

//не жа жирно ли серву
//влезет ли 
func (r *Runner) fits(ctx context.Context,id string) error{
	var list []struct{
		Names []string
		State string
		Labels map[string]string
	}
	filter := url.QueryEscape(`{"label":["`+memoryLabel+`"]}`)
	if err := r.docker.ask(ctx,"GET","/containers/json?all=1&filters="+filter,nil,&list); err != nil{return err}

	rule,busy := r.fresh(),0
	for _,box := range list{
		memory,err := strconv.Atoi(box.Labels[memoryLabel])
		if err != nil{return fmt.Errorf("контейнер %v без памяти: %w",box.Names,err)}
		if box.State == "running" || slices.Contains(box.Names,"/"+prefix+id){busy += memory}
	}
	if busy > rule.Memory{return fmt.Errorf("%w: вместе с работающими выйдет %d гб, можно до %d",rules.ErrForbidden,busy,rule.Memory)}

	return r.lock(ctx,rule.Memory)
}