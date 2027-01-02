package redisstore

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func startMiniRESPServer(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })

	var mu sync.Mutex
	kv := map[string]string{}
	ttlMs := map[string]int64{}

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				r := bufio.NewReader(c)
				for {
					hdr, err := r.ReadString('\n')
					if err != nil {
						return
					}
					if !strings.HasPrefix(hdr, "*") {
						return
					}
					argc, _ := strconv.Atoi(strings.TrimSpace(hdr[1:]))
					args := make([]string, 0, argc)
					for i := 0; i < argc; i++ {
						szLine, _ := r.ReadString('\n')
						sz, _ := strconv.Atoi(strings.TrimSpace(szLine[1:]))
						buf := make([]byte, sz+2)
						_, _ = io.ReadFull(r, buf)
						args = append(args, string(buf[:sz]))
					}
					if len(args) == 0 {
						continue
					}
					cmd := strings.ToUpper(args[0])
					mu.Lock()
					switch cmd {
					case "PING":
						_, _ = c.Write([]byte("+PONG\r\n"))
					case "AUTH", "SELECT", "CLIENT":
						_, _ = c.Write([]byte("+OK\r\n"))
					case "PEXPIRE":
						if len(args) >= 3 {
							ms, _ := strconv.ParseInt(args[2], 10, 64)
							ttlMs[args[1]] = ms
						}
						_, _ = c.Write([]byte(":1\r\n"))
					case "PTTL":
						tVal := int64(-1)
						if _, exists := kv[args[1]]; !exists {
							tVal = -2
						} else if ms, hasTTL := ttlMs[args[1]]; hasTTL && ms > 0 {
							tVal = ms
						}
						_, _ = fmt.Fprintf(c, ":%d\r\n", tVal)
					case "SET":
						kv[args[1]] = args[2]
						_, _ = c.Write([]byte("+OK\r\n"))
					case "GET":
						if val, ok := kv[args[1]]; ok {
							_, _ = fmt.Fprintf(c, "$%d\r\n%s\r\n", len(val), val)
						} else {
							_, _ = c.Write([]byte("$-1\r\n"))
						}
					case "DEL":
						for _, k := range args[1:] {
							delete(kv, k)
							delete(ttlMs, k)
						}
						_, _ = c.Write([]byte(":1\r\n"))
					case "INCR":
						cur, _ := strconv.ParseInt(kv[args[1]], 10, 64)
						cur++
						kv[args[1]] = strconv.FormatInt(cur, 10)
						_, _ = fmt.Fprintf(c, ":%d\r\n", cur)
					case "EVALSHA":
						_, _ = c.Write([]byte("-NOSCRIPT No matching script. Please use EVAL.\r\n"))
					case "EVAL":
						// EVAL <script> 1 <key> <window_ms>
						if len(args) >= 5 {
							k := args[3]
							winMs, _ := strconv.ParseInt(args[4], 10, 64)
							cur, _ := strconv.ParseInt(kv[k], 10, 64)
							cur++
							kv[k] = strconv.FormatInt(cur, 10)
							if winMs > 0 && (cur == 1 || ttlMs[k] <= 0) {
								ttlMs[k] = winMs
							}
							_, _ = fmt.Fprintf(c, ":%d\r\n", cur)
						} else {
							_, _ = c.Write([]byte("-ERR wrong number of arguments for eval\r\n"))
						}
					default:
						_, _ = c.Write([]byte("-ERR unsupported command\r\n"))
					}
					mu.Unlock()
				}
			}(conn)
		}
	}()
	return ln.Addr().String()
}

func TestRedisRESP2ClientSetGetDelAndIncrWindow(t *testing.T) {
	addr := startMiniRESPServer(t)
	cli := New(addr, "secret", 1)
	if err := cli.Ping(); err != nil {
		t.Fatalf("ping failed: %v", err)
	}
	if err := cli.Set("otp:13800138000", "654321", 5*time.Minute); err != nil {
		t.Fatalf("set failed: %v", err)
	}
	got, ok, err := cli.Get("otp:13800138000")
	if err != nil || !ok || got != "654321" {
		t.Fatalf("expected 654321, got %q ok=%v err=%v", got, ok, err)
	}
	c1, err := cli.IncrWindow("rl:sms:13800138000", time.Minute)
	if err != nil || c1 != 1 {
		t.Fatalf("expected incr=1, got %d err=%v", c1, err)
	}
	c2, _ := cli.IncrWindow("rl:sms:13800138000", time.Minute)
	if c2 != 2 {
		t.Fatalf("expected incr=2, got %d", c2)
	}
	_ = cli.Del("otp:13800138000")
	if _, ok, _ := cli.Get("otp:13800138000"); ok {
		t.Fatalf("expected key deleted")
	}
}
