package httpserver

import (
	"bufio"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type redisRateLimiter struct {
	address  string
	useTLS   bool
	username string
	password string
	database int
	logger   *slog.Logger
	pool     chan *redisLimiterConn
}

type redisLimiterConn struct {
	conn   net.Conn
	reader *bufio.Reader
}

func newRedisRateLimiter(rawURL string, logger *slog.Logger) (*redisRateLimiter, error) {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return nil, err
	}
	if parsed.Scheme != "redis" && parsed.Scheme != "rediss" {
		return nil, errors.New("REDIS_URL must use redis:// or rediss://")
	}
	address := parsed.Host
	if !strings.Contains(address, ":") {
		address += ":6379"
	}
	database := 0
	if path := strings.Trim(parsed.Path, "/"); path != "" {
		database, err = strconv.Atoi(path)
		if err != nil {
			return nil, errors.New("REDIS_URL database must be a number")
		}
	}
	username := ""
	password := ""
	if parsed.User != nil {
		username = parsed.User.Username()
		password, _ = parsed.User.Password()
	}
	return &redisRateLimiter{
		address: address, useTLS: parsed.Scheme == "rediss", username: username,
		password: password, database: database, logger: logger,
		pool: make(chan *redisLimiterConn, 8),
	}, nil
}

func (r *redisRateLimiter) allow(key string, limit int, window time.Duration) (bool, error) {
	connection, err := r.acquire()
	if err != nil {
		return false, err
	}
	_ = connection.conn.SetDeadline(time.Now().Add(2 * time.Second))
	script := "local n=redis.call('INCR',KEYS[1]); if n==1 then redis.call('PEXPIRE',KEYS[1],ARGV[1]) end; return n"
	if err := writeRedisCommand(connection.conn, "EVAL", script, "1", "starpage:rate:"+key, strconv.FormatInt(window.Milliseconds(), 10)); err != nil {
		_ = connection.conn.Close()
		return false, err
	}
	count, err := readRedisInteger(connection.reader)
	if err != nil {
		_ = connection.conn.Close()
		return false, err
	}
	_ = connection.conn.SetDeadline(time.Time{})
	select {
	case r.pool <- connection:
	default:
		_ = connection.conn.Close()
	}
	return count <= int64(limit), nil
}

func (r *redisRateLimiter) acquire() (*redisLimiterConn, error) {
	select {
	case connection := <-r.pool:
		return connection, nil
	default:
	}
	var conn net.Conn
	var err error
	dialer := &net.Dialer{Timeout: 2 * time.Second}
	if r.useTLS {
		conn, err = tls.DialWithDialer(dialer, "tcp", r.address, &tls.Config{MinVersion: tls.VersionTLS12, ServerName: hostnameOnly(r.address)})
	} else {
		conn, err = dialer.Dial("tcp", r.address)
	}
	if err != nil {
		return nil, err
	}
	connection := &redisLimiterConn{conn: conn, reader: bufio.NewReader(conn)}
	if r.password != "" {
		args := []string{"AUTH", r.password}
		if r.username != "" {
			args = []string{"AUTH", r.username, r.password}
		}
		if err := writeRedisCommand(conn, args...); err != nil {
			_ = conn.Close()
			return nil, err
		}
		if err := readRedisSimpleOK(connection.reader); err != nil {
			_ = conn.Close()
			return nil, err
		}
	}
	if r.database > 0 {
		if err := writeRedisCommand(conn, "SELECT", strconv.Itoa(r.database)); err != nil {
			_ = conn.Close()
			return nil, err
		}
		if err := readRedisSimpleOK(connection.reader); err != nil {
			_ = conn.Close()
			return nil, err
		}
	}
	return connection, nil
}

func hostnameOnly(address string) string {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return address
	}
	return host
}

func writeRedisCommand(writer io.Writer, args ...string) error {
	var builder strings.Builder
	builder.WriteString("*")
	builder.WriteString(strconv.Itoa(len(args)))
	builder.WriteString("\r\n")
	for _, arg := range args {
		builder.WriteString("$")
		builder.WriteString(strconv.Itoa(len(arg)))
		builder.WriteString("\r\n")
		builder.WriteString(arg)
		builder.WriteString("\r\n")
	}
	_, err := io.WriteString(writer, builder.String())
	return err
}

func readRedisSimpleOK(reader *bufio.Reader) error {
	line, err := reader.ReadString('\n')
	if err != nil {
		return err
	}
	if !strings.HasPrefix(line, "+OK") {
		return fmt.Errorf("redis command failed: %s", strings.TrimSpace(line))
	}
	return nil
}

func readRedisInteger(reader *bufio.Reader) (int64, error) {
	line, err := reader.ReadString('\n')
	if err != nil {
		return 0, err
	}
	line = strings.TrimSpace(line)
	if !strings.HasPrefix(line, ":") {
		return 0, fmt.Errorf("unexpected redis reply: %s", line)
	}
	return strconv.ParseInt(strings.TrimPrefix(line, ":"), 10, 64)
}
