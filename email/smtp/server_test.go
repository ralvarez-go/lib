package smtp_test

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"fmt"
	"io"
	"math/big"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const certValidity = time.Hour

// scriptedServer is an in-process SMTP server whose exchange can be shaped per
// test: STARTTLS on or off, implicit TLS, required AUTH, per-command replies
// and delays. It records everything it accepts.
type scriptedServer struct {
	cert        tls.Certificate
	listener    net.Listener
	Replies     map[string]string
	Delays      map[string]time.Duration
	RootCAs     *x509.CertPool
	Greeting    string
	AuthMechs   string
	password    string
	username    string
	messages    []receivedMessage
	authLines   []string
	authed      []string
	wg          sync.WaitGroup
	mu          sync.Mutex
	sawTLS      bool
	StartTLS    bool
	Implicit    bool
	RequireAuth bool
}

type receivedMessage struct {
	From string
	Data string
	To   []string
}

func newScriptedServer(t *testing.T, configure func(*scriptedServer)) *scriptedServer {
	t.Helper()

	cert, pool := selfSignedCert(t)
	srv := &scriptedServer{ //nolint:exhaustruct_v5 // runtime state is zero until Listen
		Greeting:  "220 scripted ESMTP ready",
		Replies:   map[string]string{},
		Delays:    map[string]time.Duration{},
		RootCAs:   pool,
		cert:      cert,
		AuthMechs: "PLAIN LOGIN",
		username:  "user",
		password:  "secret",
	}
	if configure != nil {
		configure(srv)
	}

	var lc net.ListenConfig
	ln, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	if srv.Implicit {
		ln = tls.NewListener(ln, serverTLS(cert))
	}
	srv.listener = ln

	srv.wg.Go(srv.acceptLoop)
	t.Cleanup(func() {
		_ = ln.Close()
		srv.wg.Wait()
	})
	return srv
}

func (s *scriptedServer) Host() string {
	host, _, _ := net.SplitHostPort(s.listener.Addr().String())
	return host
}

func (s *scriptedServer) Port() int {
	_, port, _ := net.SplitHostPort(s.listener.Addr().String())
	var p int
	_, _ = fmt.Sscanf(port, "%d", &p)
	return p
}

func (s *scriptedServer) Messages() []receivedMessage {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]receivedMessage(nil), s.messages...)
}

func (s *scriptedServer) Authenticated() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.authed...)
}

// AuthCommands returns every AUTH command line received, whether or not it succeeded.
func (s *scriptedServer) AuthCommands() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.authLines...)
}

func (s *scriptedServer) SawTLS() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sawTLS
}

func (s *scriptedServer) acceptLoop() {
	for {
		conn, err := s.listener.Accept()
		if err != nil {
			return
		}
		s.wg.Go(func() {
			defer conn.Close()
			s.serve(conn)
		})
	}
}

func (s *scriptedServer) reply(verb, def string) string {
	if d := s.Delays[verb]; d > 0 {
		time.Sleep(d)
	}
	if r, ok := s.Replies[verb]; ok {
		return r
	}
	return def
}

//nolint:gocognit,gocyclo,cyclop,funlen // a protocol state machine reads best as one switch
func (s *scriptedServer) serve(conn net.Conn) {
	var (
		rd      = bufio.NewReader(conn)
		wr      = conn
		isTLS   = s.Implicit
		authed  bool
		from    string
		rcpts   []string
		say     = func(line string) { _, _ = io.WriteString(wr, line+"\r\n") }
		readCmd = func() (string, bool) {
			line, err := rd.ReadString('\n')
			return strings.TrimRight(line, "\r\n"), err == nil
		}
	)
	if isTLS {
		s.markTLS()
	}
	say(s.Greeting)

	for {
		line, ok := readCmd()
		if !ok {
			return
		}
		verb, arg, _ := strings.Cut(line, " ")
		verb = strings.ToUpper(verb)

		switch verb {
		case "EHLO", "HELO":
			lines := []string{"scripted"}
			if s.StartTLS && !isTLS {
				lines = append(lines, "STARTTLS")
			}
			lines = append(lines, "AUTH "+s.AuthMechs)
			for i, l := range lines {
				sep := "-"
				if i == len(lines)-1 {
					sep = " "
				}
				say("250" + sep + l)
			}
		case "STARTTLS":
			if !s.StartTLS || isTLS {
				say("502 not supported")
				continue
			}
			say("220 go ahead")
			tc := tls.Server(conn, serverTLS(s.cert))
			if err := tc.HandshakeContext(context.Background()); err != nil {
				return
			}
			rd, wr, isTLS = bufio.NewReader(tc), tc, true
			s.markTLS()
		case "AUTH":
			mech, initial, _ := strings.Cut(arg, " ")
			s.mu.Lock()
			s.authLines = append(s.authLines, line)
			s.mu.Unlock()
			if r := s.Replies["AUTH"]; r != "" {
				say(r)
				continue
			}
			user, pass, ok2 := s.readCredentials(mech, initial, say, readCmd)
			if ok2 && user == s.username && pass == s.password {
				authed = true
				s.mu.Lock()
				s.authed = append(s.authed, user)
				s.mu.Unlock()
				say("235 2.7.0 authenticated")
			} else {
				say("535 5.7.8 bad credentials")
			}
		case "MAIL":
			if s.RequireAuth && !authed {
				say("530 5.7.0 authentication required")
				continue
			}
			from = arg
			rcpts = nil
			say(s.reply("MAIL", "250 ok"))
		case "RCPT":
			r := s.reply("RCPT", "250 ok")
			if strings.HasPrefix(r, "250") {
				rcpts = append(rcpts, arg)
			}
			say(r)
		case "DATA":
			r := s.reply("DATA", "354 end with <CRLF>.<CRLF>")
			say(r)
			if !strings.HasPrefix(r, "354") {
				continue
			}
			var sb strings.Builder
			for {
				l, ok2 := readCmd()
				if !ok2 {
					return
				}
				if l == "." {
					break
				}
				sb.WriteString(strings.TrimPrefix(l, ".") + "\n")
			}
			s.mu.Lock()
			s.messages = append(s.messages, receivedMessage{From: from, To: rcpts, Data: sb.String()})
			s.mu.Unlock()
			say(s.reply("DATA_END", "250 queued"))
		case "RSET", "NOOP":
			say("250 ok")
		case "QUIT":
			say("221 bye")
			return
		default:
			say("502 unknown command")
		}
	}
}

func (s *scriptedServer) markTLS() {
	s.mu.Lock()
	s.sawTLS = true
	s.mu.Unlock()
}

func (s *scriptedServer) readCredentials(
	mech, initial string, say func(string), readCmd func() (string, bool),
) (user, pass string, ok bool) {
	decode := func(v string) string {
		b, err := base64.StdEncoding.DecodeString(v)
		if err != nil {
			return ""
		}
		return string(b)
	}
	switch strings.ToUpper(mech) {
	case "PLAIN":
		if initial == "" {
			say("334 ")
			line, ok := readCmd()
			if !ok {
				return "", "", false
			}
			initial = line
		}
		parts := strings.Split(decode(initial), "\x00")
		if len(parts) != 3 { //nolint:mnd // authzid, authcid, password
			return "", "", false
		}
		return parts[1], parts[2], true
	case "LOGIN":
		say("334 " + base64.StdEncoding.EncodeToString([]byte("Username:")))
		u, ok := readCmd()
		if !ok {
			return "", "", false
		}
		say("334 " + base64.StdEncoding.EncodeToString([]byte("Password:")))
		p, ok := readCmd()
		if !ok {
			return "", "", false
		}
		return decode(u), decode(p), true
	default:
		return "", "", false
	}
}

func serverTLS(cert tls.Certificate) *tls.Config {
	return &tls.Config{ //nolint:exhaustruct_v5 // stdlib
		Certificates: []tls.Certificate{cert},
		MinVersion:   tls.VersionTLS12,
	} //nolint:exhaustruct_v5 // stdlib
}

func selfSignedCert(t *testing.T) (tls.Certificate, *x509.CertPool) {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	tmpl := &x509.Certificate{ //nolint:exhaustruct_v5 // stdlib
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "scripted-smtp"}, //nolint:exhaustruct_v5 // stdlib
		NotBefore:             time.Now().Add(-time.Minute),
		NotAfter:              time.Now().Add(certValidity),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IsCA:                  true,
		IPAddresses:           []net.IP{net.IPv4(127, 0, 0, 1)},
		DNSNames:              []string{"localhost"},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	require.NoError(t, err)
	parsed, err := x509.ParseCertificate(der)
	require.NoError(t, err)

	pool := x509.NewCertPool()
	pool.AddCert(parsed)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, pool //nolint:exhaustruct_v5 // stdlib
}
