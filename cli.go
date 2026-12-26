// Package cli provides commands, flags, and interactive terminal tools.
package cli

import (
	"errors"
	"fmt"
	"os"

	"github.com/adrianliechti/go-cli/tty"
)

var ErrUserAborted = errors.New("user aborted")

func IsTerminal() bool {
	return tty.IsTerminal(os.Stdout)
}

func Info(v ...any) {
	os.Stdout.WriteString(fmt.Sprintln(v...))
}

func Infof(format string, a ...any) {
	v := fmt.Sprintf(format, a...)
	Info(v)
}

func Warn(v ...any) {
	s := themeWarning(fmt.Sprint(v...))
	os.Stderr.WriteString(s + "\n")
}

func Warnf(format string, a ...any) {
	v := fmt.Sprintf(format, a...)
	Warn(v)
}

func Error(v ...any) {
	s := themeError(fmt.Sprint(v...))
	os.Stderr.WriteString(s + "\n")
}

func Errorf(format string, a ...any) {
	v := fmt.Sprintf(format, a...)
	Error(v)
}

func Fatal(v ...any) {
	Error(v...)
	os.Exit(1)
}

func Fatalf(format string, a ...any) {
	v := fmt.Sprintf(format, a...)
	Fatal(v)
}

func must[T any](value T, err error) T {
	if err != nil {
		Fatal(err)
	}
	return value
}

func Debug(v ...any) {
	s := themeMuted(fmt.Sprint(v...))
	os.Stderr.WriteString(s + "\n")
}

func Debugf(format string, a ...any) {
	v := fmt.Sprintf(format, a...)
	Debug(v)
}

func Title(val string) {
	fmt.Println(bold(underline(themeHighlight(val))))
}
