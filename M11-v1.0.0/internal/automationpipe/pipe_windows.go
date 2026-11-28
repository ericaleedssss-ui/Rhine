package automationpipe

import (
	"context"
	"errors"
	"net"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
)

func endpoint() (string, *windows.SID, error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return "", nil, err
	}
	sid := user.User.Sid
	return `\\.\pipe\Rhine-M11-automation-` + sid.String(), sid, nil
}

func Listen() (net.Listener, error) {
	path, sid, err := endpoint()
	if err != nil {
		return nil, err
	}
	return winio.ListenPipe(path, &winio.PipeConfig{
		SecurityDescriptor: "D:P(A;;GA;;;" + sid.String() + ")",
	})
}

func Dial(ctx context.Context) (net.Conn, error) {
	path, sid, err := endpoint()
	if err != nil {
		return nil, err
	}
	return dial(ctx, path, sid)
}

func dial(ctx context.Context, path string, sid *windows.SID) (net.Conn, error) {
	conn, err := winio.DialPipeAccessImpLevel(ctx, path, windows.GENERIC_READ|windows.GENERIC_WRITE, winio.PipeImpLevelIdentification)
	if err != nil {
		return nil, err
	}
	if err := verifyServer(conn, sid); err != nil {
		conn.Close()
		return nil, err
	}
	return conn, nil
}

func verifyServer(conn net.Conn, sid *windows.SID) error {
	file, ok := conn.(interface{ Fd() uintptr })
	if !ok {
		return errors.New("Rhine pipe did not expose its file handle")
	}
	var pid uint32
	if err := windows.GetNamedPipeServerProcessId(windows.Handle(file.Fd()), &pid); err != nil {
		return err
	}
	process, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(process)
	var token windows.Token
	if err := windows.OpenProcessToken(process, windows.TOKEN_QUERY, &token); err != nil {
		return err
	}
	defer token.Close()
	user, err := token.GetTokenUser()
	if err != nil {
		return err
	}
	if !sid.Equals(user.User.Sid) {
		return errors.New("Rhine pipe belongs to a different Windows account")
	}
	return nil
}
