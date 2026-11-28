package automationpipe

import (
	"context"
	"io"
	"testing"
	"time"

	"github.com/Microsoft/go-winio"
)

// The companion can connect to a local pipe served by its own Windows account.
func TestLocalAutomationPipe(t *testing.T) {
	_, sid, err := endpoint()
	if err != nil {
		t.Fatal(err)
	}
	ln, err := winio.ListenPipe(`\\.\pipe\Rhine-M11-automation-test-`+t.Name()+"-"+time.Now().Format("150405.000000000"),
		&winio.PipeConfig{SecurityDescriptor: "D:P(A;;GA;;;" + sid.String() + ")"})
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	out := make(chan error, 1)
	go func() {
		c, err := ln.Accept()
		if err == nil {
			_, err = io.WriteString(c, "rhine")
			c.Close()
		}
		out <- err
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	conn, err := dial(ctx, ln.Addr().String(), sid)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	msg := make([]byte, 5)
	if _, err := io.ReadFull(conn, msg); err != nil || string(msg) != "rhine" {
		t.Fatalf("read %q: %v", msg, err)
	}
	if err := <-out; err != nil {
		t.Fatal(err)
	}
}
