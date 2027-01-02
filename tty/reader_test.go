//go:build unix

package tty

import (
	"errors"
	"io"
	"os"
	"testing"
	"time"
)

func TestReader(t *testing.T) {
	in, out, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	r, err := NewReader(in)
	if err != nil {
		t.Fatal(err)
	}
	if r.Wait(0) || r.Wait(time.Millisecond) {
		t.Fatal("empty pipe is ready")
	}
	io.WriteString(out, "abc")
	b := make([]byte, 2)
	if n, err := r.Read(b); n != 2 || err != nil || !r.Wait(0) || !r.Wait(time.Hour) {
		t.Fatalf("read %d, %v", n, err)
	}
	if n, err := r.Read(b); n != 1 || err != nil {
		t.Fatalf("read %d, %v", n, err)
	}

	// A canceled read takes nothing that comes later.
	done := make(chan error)
	go func() {
		_, err := r.Read(b)
		done <- err
	}()
	time.Sleep(10 * time.Millisecond)
	r.Cancel()
	r.Cancel()
	if err := <-done; !errors.Is(err, ErrCanceled) {
		t.Fatal(err)
	}
	io.WriteString(out, "next")
	if _, err := r.Read(b); !errors.Is(err, ErrCanceled) || r.Wait(time.Hour) {
		t.Fatal(err)
	}
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	r, err = NewReader(in)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	out.Close()
	if data, err := io.ReadAll(r); string(data) != "next" || err != nil {
		t.Fatalf("read %q, %v", data, err)
	}
}
