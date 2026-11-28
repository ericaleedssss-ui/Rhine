package app

import (
	"bufio"
	"encoding/json"
	"log"
	"net"
	"sync"
	"time"

	"netease-music-mygo/internal/automationpipe"
)

type automationServer struct {
	listener net.Listener
	mu       sync.Mutex
	closed   bool
	conns    map[net.Conn]struct{}
	busy     sync.Mutex
}

func (a *app) startAutomation() {
	listener, err := automationpipe.Listen()
	if err != nil {
		log.Printf("rhine: local control: %v", err)
		return
	}
	s := &automationServer{listener: listener, conns: make(map[net.Conn]struct{})}
	a.automation = s
	go s.accept(a.automate)
}

func (s *automationServer) accept(run func(automationRequest) (automationResponse, error)) {
	for {
		conn, err := s.listener.Accept()
		if err != nil {
			return
		}
		s.mu.Lock()
		if s.closed || len(s.conns) >= 8 {
			s.mu.Unlock()
			conn.Close()
			continue
		}
		s.conns[conn] = struct{}{}
		s.mu.Unlock()
		go func() {
			defer func() {
				conn.Close()
				s.mu.Lock()
				delete(s.conns, conn)
				s.mu.Unlock()
			}()
			_ = conn.SetDeadline(time.Now().Add(25 * time.Second))
			lines := bufio.NewScanner(conn)
			lines.Buffer(make([]byte, 4096), 1024*1024)
			if !lines.Scan() {
				return
			}
			var req automationRequest
			var response automationResponse
			if err := json.Unmarshal(lines.Bytes(), &req); err != nil {
				response.Error = "invalid automation request"
			} else {
				s.busy.Lock()
				var err error
				response, err = run(req)
				s.busy.Unlock()
				if err != nil {
					response.Error = err.Error()
				}
			}
			_ = json.NewEncoder(conn).Encode(response)
		}()
	}
}

func (a *app) stopAutomation() {
	s := a.automation
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	s.listener.Close()
	for conn := range s.conns {
		conn.Close()
	}
}
