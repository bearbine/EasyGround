package terminal

import (
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"golang.org/x/term"
)

//ввод не с клавиатуры не принимаем
var errNotTerminal = errors.New("пароль вводится только с клавы в терминале")

//если нажать CTRL+C во время ввода то процесс умрет раньше
//чем x term вернет эхо
//фиксим баг который появился, и ловим сигнал сами
func restoreOnInterrupt(fd int, state *term.State)(stop func()){
	sigs := make(chan os.Signal,1)
	signal.Notify(sigs,os.Interrupt,syscall.SIGTERM)
	done := make(chan struct{})
	go func(){
		select{
		case <-sigs:
			_=term.Restore(fd,state)
			fmt.Fprintln(os.Stderr)
			os.Exit(130) //код выхода по CTRL+C
		case <-done:
		}
	}()
	return func(){
		signal.Stop(sigs)
		close(done)
	}
}
//====================================
//читаем строку омияя эхо
//пишет в стдерр
func ReadTerminalPassword(prompt string)(string,error){
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd){return "", errNotTerminal}

	state,err := term.GetState(fd)
	if err != nil{return "",fmt.Errorf("состояние терма: %w",err)}

	stop := restoreOnInterrupt(fd,state)
	defer stop()

	fmt.Fprint(os.Stderr,prompt)
	password,err := term.ReadPassword(fd)
	fmt.Fprintln(os.Stderr)
	if err != nil{return "",err}

	return string(password),nil
}