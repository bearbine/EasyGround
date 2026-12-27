package console

import(
	"context"
	"fmt"
	"slices"
	"sync"
)

const(
	keepLines = 200 //скок ласт помню
	queueSize = 100 //скок могут ждать
)

//одна строка
type Line struct{
	N int64 //номер
	Text string
}

//вьюер тот кто смотрит консоль
type viewer struct{
	lines chan Line //строки
	skipped int //скок не поулчил
}

//консоль сервера
type Console struct{
	mu sync.Mutex
	next int64 //номер некст строки
	last []Line //ласт строки
	viewers map[*viewer]bool //все кто смотрит
}

//================================================

//новая консоль
func New() *Console{return &Console{next:1,viewers:make(map[*viewer]bool)}}

//сервер написал строку
func (c *Console) Write(text string){
	c.mu.Lock()
	defer c.mu.Unlock()
	line := Line{c.next,Clean(text)}
	c.next++
	c.last = append(c.last,line)
	if len(c.last) > keepLines{c.last = slices.Clone(c.last[len(c.last)-keepLines:])}
	
	for v:= range c.viewers{v.give(line)}
}

//открыть консоль
func (c *Console) Watch(ctx context.Context,after int64) <- chan Line{
	c.mu.Lock()
	defer c.mu.Unlock()
	if after >= c.next{after = 0}
	v := &viewer{lines:make(chan Line,keepLines+queueSize)}
	for _,line := range c.last{if line.N > after{v.lines <- line}}
	c.viewers[v] = true

	context.AfterFunc(ctx,func(){
		c.mu.Lock()
		defer c.mu.Unlock()
		delete(c.viewers,v)
		close(v.lines)
	})
	return v.lines
}

//отдаю строку вьюеру
func (v *viewer) give(line Line){
	if len(v.lines) > cap(v.lines)-2{v.skipped++;return}
	if v.skipped > 0{
		v.lines <- Line{line.N-1,fmt.Sprintf("... пропущено строк: %d ...",v.skipped)}
		v.skipped = 0
	}
	v.lines <- line
}