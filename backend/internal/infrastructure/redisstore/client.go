// Package redisx wraps the official github.com/redis/go-redis/v9 pooled client
// for distributed rate-limiting, SMS OTP verification, and OAuth session state.
package redisstore

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

type Client struct {
	addr    string
	rdb     *redis.Client
	timeout time.Duration
}

func New(addr, password string, db int) *Client {
	trimmed := strings.TrimSpace(addr)
	if trimmed == "" {
		return nil
	}
	timeout := 1500 * time.Millisecond
	rdb := redis.NewClient(&redis.Options{
		Addr:            trimmed,
		Password:        password,
		DB:              db,
		Protocol:        2,
		DisableIdentity: true,
		DialTimeout:     timeout,
		ReadTimeout:     timeout,
		WriteTimeout:    timeout,
		PoolSize:        32,
		MinIdleConns:    2,
	})
	return &Client{
		addr:    trimmed,
		rdb:     rdb,
		timeout: timeout,
	}
}

func (c *Client) Enabled() bool {
	return c != nil && c.rdb != nil && c.addr != ""
}

func (c *Client) Close() error {
	if !c.Enabled() {
		return nil
	}
	return c.rdb.Close()
}

func (c *Client) ctx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), c.timeout*2)
}

func (c *Client) Ping() error {
	if !c.Enabled() {
		return errors.New("redis not configured")
	}
	ctx, cancel := c.ctx()
	defer cancel()
	return c.rdb.Ping(ctx).Err()
}

func (c *Client) Get(key string) (string, bool, error) {
	if !c.Enabled() {
		return "", false, nil
	}
	ctx, cancel := c.ctx()
	defer cancel()
	val, err := c.rdb.Get(ctx, key).Result()
	if errors.Is(err, redis.Nil) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return val, true, nil
}

func (c *Client) Set(key, value string, ttl time.Duration) error {
	if !c.Enabled() {
		return nil
	}
	ctx, cancel := c.ctx()
	defer cancel()
	return c.rdb.Set(ctx, key, value, ttl).Err()
}

func (c *Client) Del(keys ...string) error {
	if !c.Enabled() || len(keys) == 0 {
		return nil
	}
	ctx, cancel := c.ctx()
	defer cancel()
	return c.rdb.Del(ctx, keys...).Err()
}

var incrWindowScript = redis.NewScript(`
local current = redis.call("INCR", KEYS[1])
local window_ms = tonumber(ARGV[1])
if window_ms and window_ms > 0 then
	if current == 1 or redis.call("PTTL", KEYS[1]) < 0 then
		redis.call("PEXPIRE", KEYS[1], window_ms)
	end
end
return current
`)

// IncrWindow atomically increments a rate-limit counter key and sets/repairs its PX window in a single Lua script.
func (c *Client) IncrWindow(key string, window time.Duration) (int64, error) {
	if !c.Enabled() {
		return 0, errors.New("redis not configured")
	}
	ctx, cancel := c.ctx()
	defer cancel()
	ms := window.Milliseconds()
	if window > 0 && ms <= 0 {
		ms = 1
	}
	return incrWindowScript.Run(ctx, c.rdb, []string{key}, ms).Int64()
}
