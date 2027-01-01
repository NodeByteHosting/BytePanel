package mail

import (
	"bytes"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"strings"
	"time"
)

type Server struct {
	Host       string
	Port       string
	Username   string
	Password   string
	Encryption string
	FromEmail  string
	FromName   string
	Timeout    time.Duration
}

type Attachment struct {
	Name        string
	ContentType string
	Data        []byte
}

type Message struct {
	To          []string
	Cc          []string
	Bcc         []string
	ReplyTo     string
	Subject     string
	HTML        string
	Headers     map[string]string
	Attachments []Attachment
}

func address(name, email string) string {
	if name == "" {
		return email
	}
	return (&mail.Address{Name: name, Address: email}).String()
}

func boundary() string {
	var b [12]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func messageID(from string) string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	domain := "localhost"
	if at := strings.LastIndex(from, "@"); at >= 0 {
		domain = from[at+1:]
	}
	return "<" + hex.EncodeToString(b[:]) + "@" + domain + ">"
}

func (s Server) Build(m Message, now time.Time) []byte {
	var b bytes.Buffer
	header := func(k, v string) { b.WriteString(k + ": " + v + "\r\n") }
	header("From", address(s.FromName, s.FromEmail))
	header("To", strings.Join(m.To, ", "))
	if len(m.Cc) > 0 {
		header("Cc", strings.Join(m.Cc, ", "))
	}
	if m.ReplyTo != "" {
		header("Reply-To", m.ReplyTo)
	}
	header("Subject", mime.QEncoding.Encode("utf-8", m.Subject))
	header("Date", now.Format(time.RFC1123Z))
	if _, custom := m.Headers["Message-ID"]; !custom {
		header("Message-ID", messageID(s.FromEmail))
	}
	for k, v := range m.Headers {
		header(k, v)
	}
	header("MIME-Version", "1.0")
	htmlPart := func(w *bytes.Buffer) {
		w.WriteString("Content-Type: text/html; charset=utf-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n")
		qp := quotedprintable.NewWriter(w)
		qp.Write([]byte(m.HTML))
		qp.Close()
		w.WriteString("\r\n")
	}
	if len(m.Attachments) == 0 {
		htmlPart(&b)
		return b.Bytes()
	}
	mixed := boundary()
	header("Content-Type", `multipart/mixed; boundary="`+mixed+`"`)
	b.WriteString("\r\n--" + mixed + "\r\n")
	htmlPart(&b)
	for _, a := range m.Attachments {
		contentType := a.ContentType
		if contentType == "" {
			contentType = "application/octet-stream"
		}
		b.WriteString("--" + mixed + "\r\n")
		b.WriteString("Content-Type: " + contentType + "; name=\"" + a.Name + "\"\r\n")
		b.WriteString("Content-Transfer-Encoding: base64\r\n")
		b.WriteString("Content-Disposition: attachment; filename=\"" + a.Name + "\"\r\n\r\n")
		encoded := base64.StdEncoding.EncodeToString(a.Data)
		for len(encoded) > 76 {
			b.WriteString(encoded[:76] + "\r\n")
			encoded = encoded[76:]
		}
		b.WriteString(encoded + "\r\n")
	}
	b.WriteString("--" + mixed + "--\r\n")
	return b.Bytes()
}

type loginAuth struct{ username, password string }

func (a loginAuth) Start(*smtp.ServerInfo) (string, []byte, error) { return "LOGIN", nil, nil }

func (a loginAuth) Next(fromServer []byte, more bool) ([]byte, error) {
	if !more {
		return nil, nil
	}
	switch strings.ToLower(strings.TrimSpace(string(fromServer))) {
	case "username:":
		return []byte(a.username), nil
	case "password:":
		return []byte(a.password), nil
	}
	return nil, fmt.Errorf("unexpected LOGIN prompt %q", fromServer)
}

func (s Server) Send(m Message) error {
	if s.Host == "" {
		return errors.New("mail host is not configured")
	}
	port := s.Port
	if port == "" {
		port = "587"
	}
	timeout := s.Timeout
	if timeout == 0 {
		timeout = 30 * time.Second
	}
	addr := net.JoinHostPort(s.Host, port)
	tlsConfig := &tls.Config{ServerName: s.Host}
	var conn net.Conn
	var err error
	if strings.EqualFold(s.Encryption, "ssl") || port == "465" {
		conn, err = tls.DialWithDialer(&net.Dialer{Timeout: timeout}, "tcp", addr, tlsConfig)
	} else {
		conn, err = net.DialTimeout("tcp", addr, timeout)
	}
	if err != nil {
		return err
	}
	conn.SetDeadline(time.Now().Add(2 * timeout))
	client, err := smtp.NewClient(conn, s.Host)
	if err != nil {
		conn.Close()
		return err
	}
	defer client.Close()
	if ok, _ := client.Extension("STARTTLS"); ok {
		if _, isTLS := conn.(*tls.Conn); !isTLS {
			if err := client.StartTLS(tlsConfig); err != nil {
				return err
			}
		}
	} else if strings.EqualFold(s.Encryption, "tls") && port != "25" {
		return errors.New("the mail server does not support STARTTLS")
	}
	if s.Username != "" {
		_, mechanisms := client.Extension("AUTH")
		var auth smtp.Auth = smtp.PlainAuth("", s.Username, s.Password, s.Host)
		if !strings.Contains(strings.ToUpper(mechanisms), "PLAIN") && strings.Contains(strings.ToUpper(mechanisms), "LOGIN") {
			auth = loginAuth{s.Username, s.Password}
		}
		if err := client.Auth(auth); err != nil {
			return err
		}
	}
	if err := client.Mail(s.FromEmail); err != nil {
		return err
	}
	for _, list := range [][]string{m.To, m.Cc, m.Bcc} {
		for _, rcpt := range list {
			parsed, err := mail.ParseAddress(rcpt)
			target := rcpt
			if err == nil {
				target = parsed.Address
			}
			if err := client.Rcpt(target); err != nil {
				return err
			}
		}
	}
	w, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(s.Build(m, time.Now())); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return client.Quit()
}
