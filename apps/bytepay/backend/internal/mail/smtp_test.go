package mail

import (
	"bufio"
	"net"
	"strings"
	"testing"
	"time"
)

func fakeSMTP(t *testing.T) (string, <-chan []string) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	got := make(chan []string, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		defer ln.Close()
		r := bufio.NewReader(conn)
		write := func(s string) { conn.Write([]byte(s + "\r\n")) }
		write("220 fake")
		var lines []string
		inData := false
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				got <- lines
				return
			}
			line = strings.TrimRight(line, "\r\n")
			lines = append(lines, line)
			if inData {
				if line == "." {
					inData = false
					write("250 queued")
				}
				continue
			}
			switch {
			case strings.HasPrefix(line, "EHLO"):
				write("250-fake")
				write("250 AUTH PLAIN")
			case strings.HasPrefix(line, "AUTH"):
				write("235 ok")
			case strings.HasPrefix(line, "MAIL"), strings.HasPrefix(line, "RCPT"):
				write("250 ok")
			case line == "DATA":
				inData = true
				write("354 go")
			case line == "QUIT":
				write("221 bye")
				got <- lines
				return
			default:
				write("250 ok")
			}
		}
	}()
	return ln.Addr().String(), got
}

func TestSendDeliversHTMLMessage(t *testing.T) {
	addr, got := fakeSMTP(t)
	host, port, _ := net.SplitHostPort(addr)
	s := Server{Host: host, Port: port, Username: "u", Password: "p", Encryption: "none", FromEmail: "billing@nodebyte.test", FromName: "NodeByte", Timeout: 5 * time.Second}
	err := s.Send(Message{To: []string{"ada@example.com"}, Bcc: []string{"audit@nodebyte.test"}, Subject: "Invoice £12 ready", HTML: "<h1>Hello</h1>\n<p>long line " + strings.Repeat("x", 120) + "</p>",
		Headers: map[string]string{"Message-ID": "<12@nodebyte.test>"}})
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Join(<-got, "\n")
	for _, want := range []string{"MAIL FROM:<billing@nodebyte.test>", "RCPT TO:<ada@example.com>", "RCPT TO:<audit@nodebyte.test>", "Message-ID: <12@nodebyte.test>", "Subject: =?utf-8?q?Invoice_=C2=A312_ready?=", "Content-Type: text/html; charset=utf-8"} {
		if !strings.Contains(lines, want) {
			t.Errorf("missing %q in:\n%s", want, lines)
		}
	}
	if strings.Contains(lines, "Bcc:") {
		t.Error("Bcc must not appear in headers")
	}
}
