package ticketmail

import (
	"bufio"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"time"
)

type client struct {
	conn net.Conn
	r    *bufio.Reader
	tag  int
}

func dial(host, port string, timeout time.Duration) (*client, error) {
	if port == "" {
		port = "993"
	}
	address := net.JoinHostPort(host, port)
	dialer := &net.Dialer{Timeout: timeout}
	if port == "143" {
		return dialSTARTTLS(dialer, host, address)
	}
	conn, err := tls.DialWithDialer(dialer, "tcp", address, &tls.Config{ServerName: host})
	var plaintext tls.RecordHeaderError
	if errors.As(err, &plaintext) {
		return dialSTARTTLS(dialer, host, address)
	}
	if err != nil {
		return nil, fmt.Errorf("IMAP %s: %w", address, err)
	}
	c := newClient(conn)
	if err := c.greeting(address); err != nil {
		conn.Close()
		return nil, err
	}
	return c, nil
}

func dialSTARTTLS(dialer *net.Dialer, host, address string) (*client, error) {
	conn, err := dialer.Dial("tcp", address)
	if err != nil {
		return nil, fmt.Errorf("IMAP %s: %w", address, err)
	}
	c := newClient(conn)
	if err := c.greeting(address); err != nil {
		conn.Close()
		return nil, err
	}
	if _, err := c.command("STARTTLS"); err != nil {
		conn.Close()
		return nil, fmt.Errorf("IMAP %s has no TLS and refused STARTTLS: %w", address, err)
	}
	if c.r.Buffered() > 0 {
		conn.Close()
		return nil, fmt.Errorf("IMAP %s sent data before the TLS handshake", address)
	}
	tlsConn := tls.Client(conn, &tls.Config{ServerName: host})
	if err := tlsConn.Handshake(); err != nil {
		conn.Close()
		return nil, fmt.Errorf("IMAP %s STARTTLS: %w", address, err)
	}
	c.conn, c.r = tlsConn, bufio.NewReader(tlsConn)
	return c, nil
}

func newClient(conn net.Conn) *client {
	conn.SetDeadline(time.Now().Add(5 * time.Minute))
	return &client{conn: conn, r: bufio.NewReader(conn)}
}

func (c *client) greeting(address string) error {
	line, err := c.r.ReadString('\n')
	if err != nil {
		return fmt.Errorf("IMAP %s: %w", address, err)
	}
	if !strings.HasPrefix(line, "* OK") && !strings.HasPrefix(line, "* PREAUTH") {
		return fmt.Errorf("%s is not an IMAP server, check the ticket mail host and port", address)
	}
	return nil
}

func quote(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

type response struct {
	lines    []string
	literals [][]byte
}

func (c *client) command(format string, args ...any) (*response, error) {
	c.tag++
	tag := "A" + strconv.Itoa(c.tag)
	if _, err := fmt.Fprintf(c.conn, "%s %s\r\n", tag, fmt.Sprintf(format, args...)); err != nil {
		return nil, err
	}
	out := &response{}
	for {
		line, err := c.r.ReadString('\n')
		if err != nil {
			return nil, err
		}
		line = strings.TrimRight(line, "\r\n")
		if strings.HasSuffix(line, "}") {
			if i := strings.LastIndex(line, "{"); i >= 0 {
				n, err := strconv.Atoi(line[i+1 : len(line)-1])
				if err == nil {
					buf := make([]byte, n)
					if _, err := io.ReadFull(c.r, buf); err != nil {
						return nil, err
					}
					out.literals = append(out.literals, buf)
				}
			}
		}
		if strings.HasPrefix(line, tag+" ") {
			status := strings.TrimPrefix(line, tag+" ")
			if !strings.HasPrefix(status, "OK") {
				return nil, errors.New("IMAP: " + status)
			}
			return out, nil
		}
		out.lines = append(out.lines, line)
	}
}

func (c *client) close() {
	c.command("LOGOUT")
	c.conn.Close()
}

func fetchSince(host, port, user, password string, since time.Time) ([][]byte, error) {
	c, err := dial(host, port, 30*time.Second)
	if err != nil {
		return nil, err
	}
	defer c.close()
	if _, err := c.command("LOGIN %s %s", quote(user), quote(password)); err != nil {
		return nil, err
	}
	if _, err := c.command("SELECT INBOX"); err != nil {
		return nil, err
	}
	res, err := c.command("UID SEARCH SINCE %s", since.Format("02-Jan-2006"))
	if err != nil {
		return nil, err
	}
	var uids []string
	for _, line := range res.lines {
		if rest, ok := strings.CutPrefix(line, "* SEARCH"); ok {
			uids = append(uids, strings.Fields(rest)...)
		}
	}
	var out [][]byte
	for _, uid := range uids {
		res, err := c.command("UID FETCH %s (BODY[])", uid)
		if err != nil {
			return nil, err
		}
		out = append(out, res.literals...)
	}
	return out, nil
}
