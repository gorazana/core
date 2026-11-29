package setup

import (
	"bufio"
	"context"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"
)

// serve answers each connection with reply after reading nothing (SMTP
// greeting) or one line (Redis PING), and records what the client sent.
func serve(t *testing.T, reply string, readFirst bool) (host, port string, received chan string) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	received = make(chan string, 4)
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
			reader := bufio.NewReader(conn)
			if readFirst {
				line, _ := reader.ReadString('\n')
				received <- line
			}
			_, _ = conn.Write([]byte(reply))
			if !readFirst {
				line, _ := reader.ReadString('\n')
				received <- line
			}
			conn.Close()
		}
	}()
	addr := ln.Addr().(*net.TCPAddr)
	return "127.0.0.1", strconv.Itoa(addr.Port), received
}

func TestSystemConnectionTests(t *testing.T) {
	s := System{Timeout: time.Second}
	ctx := context.Background()

	host, port, got := serve(t, "220 mail.example.test ESMTP\r\n", false)
	if err := s.TestMail(ctx, host, port); err != nil {
		t.Fatal(err)
	}
	if line := <-got; line != "QUIT\r\n" {
		t.Fatalf("SMTP client sent %q; it must only say QUIT", line)
	}
	host, port, _ = serve(t, "554 go away\r\n", false)
	if err := s.TestMail(ctx, host, port); err == nil {
		t.Fatal("bad greeting accepted")
	}

	host, port, got = serve(t, "+PONG\r\n", true)
	if err := s.TestRedis(ctx, host, port); err != nil || <-got != "PING\r\n" {
		t.Fatal(err)
	}
	host, port, _ = serve(t, "-NOAUTH Authentication required.\r\n", true)
	if err := s.TestRedis(ctx, host, port); err == nil || !strings.Contains(err.Error(), "REDIS_PASSWORD") {
		t.Fatalf("NOAUTH: %v", err)
	}

	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	closed := strconv.Itoa(ln.Addr().(*net.TCPAddr).Port)
	ln.Close()
	if err := s.TestRedis(ctx, "127.0.0.1", closed); err == nil {
		t.Fatal("closed port accepted")
	}
	if err := s.TestDatabase(ctx, Database{Driver: "postgres", Host: "127.0.0.1", Port: closed, Name: "x", User: "x", Password: "Secret-Value-1"}); err == nil ||
		strings.Contains(err.Error(), "Secret-Value-1") {
		t.Fatalf("postgres on a closed port: %v", err)
	}
}
