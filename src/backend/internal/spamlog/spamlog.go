package spamlog

import(
	"log/slog"
	"sync"
	"time"
)

type Log struct{
	mu sync.Mutex
	last time.Time
	skipped int 
}

//===================================
func (l *Log) Warn(logger *slog.Logger,text string, args ...any){

	l.mu.Lock()
	defer l.mu.Unlock()

	if time.Since(l.last) < time.Minute{l.skipped++; return}

	logger.Warn(text,append(args,"skipped",l.skipped)...)
	l.last,l.skipped = time.Now(),0
}