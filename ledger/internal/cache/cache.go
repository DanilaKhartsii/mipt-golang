package cache

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/redis/go-redis/v9"
)

const operationTimeout = 100 * time.Millisecond

type Config struct {
	Addr     string
	Password string
	DB       int
}

// Cache хранит значения в Redis в виде JSON.
type Cache struct {
	client *redis.Client
	hits   atomic.Uint64
	misses atomic.Uint64
}

// ConfigFromEnv читает REDIS_ADDR (по умолчанию localhost:6379), REDIS_DB (по умолчанию 0) и REDIS_PASSWORD.
func ConfigFromEnv() (Config, error) {
	cfg := Config{
		Addr:     cmp.Or(os.Getenv("REDIS_ADDR"), "localhost:6379"),
		Password: os.Getenv("REDIS_PASSWORD"),
	}

	if v := os.Getenv("REDIS_DB"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			return Config{}, fmt.Errorf("REDIS_DB должна быть целым числом: %q", v)
		}
		cfg.DB = n
	}
	return cfg, nil
}

func New(cfg Config) *Cache {
	client := redis.NewClient(&redis.Options{
		Addr:                  cfg.Addr,
		Password:              cfg.Password,
		DB:                    cfg.DB,
		ContextTimeoutEnabled: true,
		DialTimeout:           operationTimeout,
		ReadTimeout:           operationTimeout,
		WriteTimeout:          operationTimeout,
		PoolTimeout:           operationTimeout,
		MaxRetries:            -1,
		DialerRetries:         1,
	})

	return &Cache{client: client}
}

// Get читает значение по ключу в v. Возвращает false, если ключа нет.
func (c *Cache) Get(ctx context.Context, key string, v any) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, operationTimeout)
	defer cancel()
	data, err := c.client.Get(ctx, key).Bytes()
	if errors.Is(err, redis.Nil) {
		log.Printf("cache_misses_total=%d", c.misses.Add(1))
		return false, nil
	}
	if err != nil {
		return false, err
	}

	if err := json.Unmarshal(data, v); err != nil {
		return false, fmt.Errorf("некорректный JSON в кеше по ключу %s: %w", key, err)
	}
	log.Printf("cache_hits_total=%d", c.hits.Add(1))
	return true, nil
}

func (c *Cache) Set(ctx context.Context, key string, v any, ttl time.Duration) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, operationTimeout)
	defer cancel()
	return c.client.Set(ctx, key, data, ttl).Err()
}

func (c *Cache) Delete(ctx context.Context, keys ...string) error {
	ctx, cancel := context.WithTimeout(ctx, operationTimeout)
	defer cancel()
	return c.client.Del(ctx, keys...).Err()
}

func (c *Cache) Close() error {
	return c.client.Close()
}
