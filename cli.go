// Package cli provides commands, flags, and interactive terminal tools.
package cli

import (
	"errors"
	"fmt"
	"os"
)

var ErrUserAborted = errors.New("user aborted")

func IsTerminal() bool {
	return isTerminalCheck()
}

func Info(v ...interface{}) {
	os.Stdout.WriteString(fmt.Sprintln(v...))
}

func Infof(format string, a ...interface{}) {
	v := fmt.Sprintf(format, a...)
	Info(v)
}

func Warn(v ...any) {
	s := themeWarning(fmt.Sprint(v...))
	os.Stderr.WriteString(s + "\n")
}

func Warnf(format string, a ...interface{}) {
	v := fmt.Sprintf(format, a...)
	Warn(v)
}

func Error(v ...any) {
	s := themeError(fmt.Sprint(v...))
	os.Stderr.WriteString(s + "\n")
}

func Errorf(format string, a ...interface{}) {
	v := fmt.Sprintf(format, a...)
	Error(v)
}

func Fatal(v ...any) {
	Error(v...)
	os.Exit(1)
}

func Fatalf(format string, a ...interface{}) {
	v := fmt.Sprintf(format, a...)
	Fatal(v)
}

func Debug(v ...any) {
	s := themeMuted(fmt.Sprint(v...))
	os.Stderr.WriteString(s + "\n")
}

func Debugf(format string, a ...interface{}) {
	v := fmt.Sprintf(format, a...)
	Debug(v)
}

func Title(val string) {
	fmt.Println(bold(underline(themeHighlight(val))))
}
