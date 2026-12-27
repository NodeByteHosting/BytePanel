package ticketmail

import (
	"bufio"
	"net"
	"regexp"
	"strings"
	"testing"
	"time"
)

var imapCommand = regexp.MustCompile(`^A\d+ [A-Z]+`)

func plaintextServer(t *testing.T, greeting string, received chan<- string) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				conn.Write([]byte(greeting + "\r\n"))
				r := bufio.NewReader(conn)
				for {
					line, err := r.ReadString('\n')
					if err != nil {
						return
					}
					line = strings.TrimSpace(line)
					if !imapCommand.MatchString(line) {
						continue
					}
					received <- line
					tag, _, _ := strings.Cut(line, " ")
					conn.Write([]byte(tag + " NO unavailable\r\n"))
				}
			}()
		}
	}()
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	return port
}

func TestDialTriesSTARTTLSWhenThePortIsPlaintext(t *testing.T) {
	received := make(chan string, 8)
	port := plaintextServer(t, "* OK IMAP ready", received)
	_, err := dial("127.0.0.1", port, 2*time.Second)
	if err == nil || !strings.Contains(err.Error(), "refused STARTTLS") {
		t.Fatalf("err = %v", err)
	}
	if got := <-received; !strings.HasSuffix(got, "STARTTLS") {
		t.Fatalf("first command = %q", got)
	}
	select {
	case got := <-received:
		t.Fatalf("sent %q after STARTTLS was refused", got)
	default:
	}
}

func TestDialRejectsServersThatAreNotIMAP(t *testing.T) {
	received := make(chan string, 8)
	port := plaintextServer(t, "220 mail.example.com ESMTP", received)
	_, err := dial("127.0.0.1", port, 2*time.Second)
	if err == nil || !strings.Contains(err.Error(), "not an IMAP server") {
		t.Fatalf("err = %v", err)
	}
	select {
	case got := <-received:
		t.Fatalf("sent %q to a non-IMAP server", got)
	default:
	}
}
