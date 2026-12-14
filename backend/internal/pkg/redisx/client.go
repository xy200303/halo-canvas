// Package redisx implements a lightweight, zero-dependency pure Go stdlib RESP2 Redis client
// supporting distributed rate-limiting, SMS OTP verification, and WeChat OAuth session state.
package redisx

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"time"
)

type Client struct {
	addr     string
	password string
	db       int
	timeout  time.Duration
}

func New(addr, password string, db int) *Client {
	trimmed := strings.TrimSpace(addr)
	if trimmed == "" {
		return nil
	}
	return &Client{
		addr:     trimmed,
		password: password,
		db:       db,
		timeout:  1500 * time.Millisecond,
	}
}

func (c *Client) Enabled() bool {
	return c != nil && c.addr != ""
}

func (c *Client) Ping() error {
	if !c.Enabled() {
		return errors.New("redis not configured")
	}
	res, err := c.do("PING")
	if err != nil {
		return err
	}
	s, _ := res.(string)
	if !strings.EqualFold(s, "PONG") {
		return fmt.Errorf("unexpected redis PING reply: %v", res)
	}
	return nil
}

func (c *Client) Get(key string) (string, bool, error) {
	if !c.Enabled() {
		return "", false, nil
	}
	res, err := c.do("GET", key)
	if err != nil || res == nil {
		return "", false, err
	}
	s, ok := res.(string)
	return s, ok, nil
}

func (c *Client) Set(key, value string, ttl time.Duration) error {
	if !c.Enabled() {
		return nil
	}
	if ttl > 0 {
		ms := max(int64(1), ttl.Milliseconds())
		_, err := c.do("SET", key, value, "PX", strconv.FormatInt(ms, 10))
		return err
	}
	_, err := c.do("SET", key, value)
	return err
}

func (c *Client) Del(keys ...string) error {
	if !c.Enabled() || len(keys) == 0 {
		return nil
	}
	args := make([]string, 0, len(keys)+1)
	args = append(args, "DEL")
	args = append(args, keys...)
	_, err := c.do(args...)
	return err
}

// IncrWindow atomically increments a rate-limit counter key and sets its PX window on count==1.
func (c *Client) IncrWindow(key string, window time.Duration) (int64, error) {
	if !c.Enabled() {
		return 0, errors.New("redis not configured")
	}
	conn, rw, err := c.dialAndAuth()
	if err != nil {
		return 0, err
	}
	defer conn.Close()

	if err := writeRESPCommand(rw.Writer, "INCR", key); err != nil {
		return 0, err
	}
	if err := rw.Flush(); err != nil {
		return 0, err
	}
	val, err := readRESPReply(rw.Reader)
	if err != nil {
		return 0, err
	}
	cnt, ok := val.(int64)
	if !ok {
		return 0, fmt.Errorf("unexpected INCR reply %T", val)
	}
	if cnt == 1 && window > 0 {
		ms := max(int64(1), window.Milliseconds())
		if err := writeRESPCommand(rw.Writer, "PEXPIRE", key, strconv.FormatInt(ms, 10)); err == nil {
			_ = rw.Flush()
			_, _ = readRESPReply(rw.Reader)
		}
	}
	return cnt, nil
}

func (c *Client) dialAndAuth() (net.Conn, *bufio.ReadWriter, error) {
	conn, err := net.DialTimeout("tcp", c.addr, c.timeout)
	if err != nil {
		return nil, nil, err
	}
	_ = conn.SetDeadline(time.Now().Add(c.timeout * 2))
	rw := bufio.NewReadWriter(bufio.NewReader(conn), bufio.NewWriter(conn))

	if c.password != "" {
		if err := writeRESPCommand(rw.Writer, "AUTH", c.password); err != nil {
			_ = conn.Close()
			return nil, nil, err
		}
		if err := rw.Flush(); err != nil {
			_ = conn.Close()
			return nil, nil, err
		}
		if _, err := readRESPReply(rw.Reader); err != nil {
			_ = conn.Close()
			return nil, nil, err
		}
	}
	if c.db > 0 {
		if err := writeRESPCommand(rw.Writer, "SELECT", strconv.Itoa(c.db)); err != nil {
			_ = conn.Close()
			return nil, nil, err
		}
		if err := rw.Flush(); err != nil {
			_ = conn.Close()
			return nil, nil, err
		}
		if _, err := readRESPReply(rw.Reader); err != nil {
			_ = conn.Close()
			return nil, nil, err
		}
	}
	return conn, rw, nil
}

func (c *Client) do(args ...string) (any, error) {
	conn, rw, err := c.dialAndAuth()
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	if err := writeRESPCommand(rw.Writer, args...); err != nil {
		return nil, err
	}
	if err := rw.Flush(); err != nil {
		return nil, err
	}
	return readRESPReply(rw.Reader)
}

func writeRESPCommand(w *bufio.Writer, args ...string) error {
	if _, err := fmt.Fprintf(w, "*%d\r\n", len(args)); err != nil {
		return err
	}
	for _, a := range args {
		if _, err := fmt.Fprintf(w, "$%d\r\n%s\r\n", len(a), a); err != nil {
			return err
		}
	}
	return nil
}

func readRESPReply(r *bufio.Reader) (any, error) {
	line, err := r.ReadString('\n')
	if err != nil {
		return nil, err
	}
	if len(line) < 3 {
		return nil, errors.New("malformed RESP line")
	}
	prefix := line[0]
	payload := strings.TrimSuffix(strings.TrimSuffix(line[1:], "\n"), "\r")
	switch prefix {
	case '+':
		return payload, nil
	case '-':
		return nil, errors.New(payload)
	case ':':
		return strconv.ParseInt(payload, 10, 64)
	case '$':
		n, err := strconv.Atoi(payload)
		if err != nil {
			return nil, err
		}
		if n < 0 {
			return nil, nil // Redis nil bulk string
		}
		buf := make([]byte, n+2)
		if _, err := io.ReadFull(r, buf); err != nil {
			return nil, err
		}
		return string(buf[:n]), nil
	default:
		return payload, nil
	}
}
