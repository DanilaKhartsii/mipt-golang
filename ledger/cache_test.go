package ledger

import (
	"bytes"
	"context"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"

	"ledger/internal/db"
	"ledger/internal/domain"
)

func TestReportCache(t *testing.T) {
	ctx := t.Context()
	start := func(image, port string, opts ...testcontainers.ContainerCustomizer) (*testcontainers.DockerContainer, string) {
		t.Helper()
		opts = append(opts, testcontainers.WithExposedPorts(port), testcontainers.WithAdditionalWaitStrategy(wait.ForListeningPort(port)))
		c, err := testcontainers.Run(ctx, image, opts...)
		testcontainers.CleanupContainer(t, c)
		if err != nil {
			t.Fatal(err)
		}
		addr, err := c.PortEndpoint(ctx, port, "")
		if err != nil {
			t.Fatal(err)
		}
		return c, addr
	}
	_, pgAddr := start("postgres:18-alpine", "5432/tcp", testcontainers.WithEnv(map[string]string{"POSTGRES_PASSWORD": "test"}),
		testcontainers.WithWaitStrategy(wait.ForLog("database system is ready to accept connections").WithOccurrence(2)))
	dsn := "postgres://postgres:test@" + pgAddr + "/postgres?sslmode=disable"
	conn, err := db.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	files, err := filepath.Glob("migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		sql, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		up, _, _ := strings.Cut(string(sql), "-- +goose Down")
		if _, err := conn.ExecContext(ctx, up); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
	}
	if _, err := conn.ExecContext(ctx, "INSERT INTO accounts (login,password_hash) VALUES ('one','test'),('two','test')"); err != nil {
		t.Fatal(err)
	}
	redis, redisAddr := start("redis:7-alpine", "6379/tcp")
	t.Setenv("DATABASE_URL", dsn)
	t.Setenv("REDIS_ADDR", redisAddr)
	t.Setenv("REDIS_PASSWORD", "")
	t.Setenv("REDIS_DB", "0")
	// Приостановленный Redis принимает TCP, но не отвечает на команды.
	stopRedis := func() {
		t.Helper()
		exit, _, err := redis.Exec(ctx, []string{"redis-cli", "CLIENT", "PAUSE", "5000", "ALL"})
		if err != nil || exit != 0 {
			t.Fatalf("CLIENT PAUSE: %d, %v", exit, err)
		}
	}
	stopRedis()
	svc, closeService, err := NewService(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer closeService()
	first := domain.WithAccount(ctx, 1)
	second := domain.WithAccount(ctx, 2)
	report := func(ctx context.Context, want float64) {
		t.Helper()
		req, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		got, err := svc.GetReportSummary(req, testDate, testDate)
		if err != nil || got.Total != want {
			t.Fatalf("отчёт = %v, %v; ожидается %v", got, err, want)
		}
	}
	report(first, 0)
	exit, _, err := redis.Exec(ctx, []string{"redis-cli", "CLIENT", "UNPAUSE"})
	if err != nil || exit != 0 {
		t.Fatalf("CLIENT UNPAUSE: %d, %v", exit, err)
	}
	var logs bytes.Buffer
	writer := log.Writer()
	log.SetOutput(&logs)
	defer log.SetOutput(writer)
	report(first, 0)
	report(first, 0)
	if !strings.Contains(logs.String(), "cache_misses_total=1") || !strings.Contains(logs.String(), "cache_hits_total=1") {
		t.Fatalf("счётчики после двух чтений: %s", &logs)
	}
	report(second, 0)
	tx := Transaction{Category: "еда", Date: testDate, Amount: 10}
	if _, err := svc.AddTransaction(first, tx); err != nil {
		t.Fatal(err)
	}
	report(first, 10)
	summary, err := svc.ImportTransactions(first, []Transaction{tx, {}, tx}, 2)
	if err != nil || summary.Accepted != 2 || summary.Rejected != 1 {
		t.Fatalf("импорт = %+v, %v", summary, err)
	}
	report(first, 30)
	logs.Reset()
	report(second, 0)
	if !strings.Contains(logs.String(), "cache_hits_total=") {
		t.Fatalf("кеш второго аккаунта: %s", &logs)
	}
}
