package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"github.com/golang-jwt/jwt/v5"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	pb "gateway/ledger/v1"
	_ "github.com/jackc/pgx/v5/stdlib"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

const jsonContentType = "application/json; charset=utf-8"

var fixture *sql.DB
var testClient pb.LedgerServiceClient = validationService{}

// При заданной тестовой БД запускаем отдельный Ledger с тем же DSN.
func TestMain(m *testing.M) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		os.Exit(m.Run())
	}
	code, err := runDatabaseTests(m, dsn)
	if err != nil {
		log.Fatal(err)
	}
	os.Exit(code)
}

func runDatabaseTests(m *testing.M, dsn string) (int, error) {
	dir, err := os.MkdirTemp("", "gateway-ledger-test")
	if err != nil {
		return 1, err
	}
	defer os.RemoveAll(dir)
	binary := filepath.Join(dir, "ledger")
	build := exec.Command("go", "build", "-C", "../../../ledger", "-o", binary, "./cmd/ledger")
	build.Stderr = os.Stderr
	if err := build.Run(); err != nil {
		return 1, err
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return 1, err
	}
	addr := listener.Addr().(*net.TCPAddr)
	listener.Close()
	ledger := exec.Command(binary)
	const testSecret = "cashcraft-integration-test-signing-key"
	ledger.Env = append(os.Environ(), "JWT_SECRET="+testSecret, "DATABASE_URL="+dsn, "LEDGER_PORT="+strconv.Itoa(addr.Port), "REDIS_ADDR=")
	ledger.Stderr = os.Stderr
	if err := ledger.Start(); err != nil {
		return 1, err
	}
	defer func() {
		ledger.Process.Kill()
		ledger.Wait()
	}()
	fixture, err = sql.Open("pgx", dsn)
	if err != nil {
		return 1, err
	}
	defer fixture.Close()
	var accountID string
	err = fixture.QueryRow("INSERT INTO accounts(login,password_hash) VALUES ($1,'unused') RETURNING id", fmt.Sprintf("gateway-test-%d", time.Now().UnixNano())).Scan(&accountID)
	if err != nil {
		return 1, err
	}
	defer fixture.Exec("DELETE FROM accounts WHERE id=$1", accountID)
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{Issuer: "cashcraft-auth", Audience: jwt.ClaimStrings{"cashcraft-gateway"}, Subject: accountID, ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour))}).SignedString([]byte(testSecret))
	if err != nil {
		return 1, err
	}
	identity := func(ctx context.Context, method string, req, reply any, conn *grpc.ClientConn, invoke grpc.UnaryInvoker, opts ...grpc.CallOption) error {
		return invoke(metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+token), method, req, reply, conn, opts...)
	}
	conn, err := grpc.NewClient(addr.String(), grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithUnaryInterceptor(identity))
	if err != nil {
		return 1, err
	}
	defer conn.Close()
	testClient = pb.NewLedgerServiceClient(conn)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if _, err := testClient.ListTransactions(ctx, &emptypb.Empty{}, grpc.WaitForReady(true)); err != nil {
		return 1, err
	}
	return m.Run(), nil
}

func TestBudgetsAPI(t *testing.T) {
	t.Run("create", func(t *testing.T) {
		resetLedger(t)

		rec := doRequest(t, http.MethodPost, "/api/budgets", `{"category":"еда","limit":5000}`)
		checkResponse(t, rec, http.StatusCreated)

		want := BudgetResponse{Category: "еда", Limit: 5000}
		if got := decodeResponse[BudgetResponse](t, rec); got != want {
			t.Errorf("body = %+v, want %+v", got, want)
		}
	})

	t.Run("list", func(t *testing.T) {
		resetLedger(t)
		mustCreateBudget(t, `{"category":"еда","limit":5000}`)

		rec := doRequest(t, http.MethodGet, "/api/budgets", "")
		checkResponse(t, rec, http.StatusOK)

		want := BudgetResponse{Category: "еда", Limit: 5000}
		if got := decodeResponse[[]BudgetResponse](t, rec); !slices.Contains(got, want) {
			t.Errorf("body = %+v, want to contain %+v", got, want)
		}
	})

	badRequests := []struct {
		name string
		body string
	}{
		{name: "bad_json", body: `{"category":"еда",`},
		{name: "unknown_field", body: `{"category":"еда","limit":5000,"currency":"RUB"}`},
		{name: "zero_limit", body: `{"category":"еда","limit":0}`},
		{name: "negative_limit", body: `{"category":"еда","limit":-100}`},
		{name: "empty_category", body: `{"category":"","limit":5000}`},
	}
	for _, tt := range badRequests {
		t.Run(tt.name, func(t *testing.T) {
			rec := doRequest(t, http.MethodPost, "/api/budgets", tt.body)
			checkError(t, rec, http.StatusBadRequest)
		})
	}
}

func TestTransactionsAPI(t *testing.T) {
	const validTransaction = `{"amount":1500,"category":"еда","description":"продукты","date":"2026-10-26"}`
	wantTransaction := TransactionResponse{
		ID:          1,
		Amount:      1500,
		Category:    "еда",
		Description: "продукты",
		Date:        "2026-10-26",
	}

	t.Run("ok", func(t *testing.T) {
		resetLedger(t)
		mustCreateBudget(t, `{"category":"еда","limit":5000}`)

		rec := doRequest(t, http.MethodPost, "/api/transactions", validTransaction)
		checkResponse(t, rec, http.StatusCreated)

		if got := decodeResponse[TransactionResponse](t, rec); got != wantTransaction {
			t.Errorf("body = %+v, want %+v", got, wantTransaction)
		}
	})

	t.Run("list", func(t *testing.T) {
		resetLedger(t)
		mustCreateBudget(t, `{"category":"еда","limit":5000}`)
		checkResponse(t, doRequest(t, http.MethodPost, "/api/transactions", validTransaction), http.StatusCreated)

		rec := doRequest(t, http.MethodGet, "/api/transactions", "")
		checkResponse(t, rec, http.StatusOK)

		want := []TransactionResponse{wantTransaction}
		if got := decodeResponse[[]TransactionResponse](t, rec); !slices.Equal(got, want) {
			t.Errorf("body = %+v, want %+v", got, want)
		}
	})

	t.Run("exceeded", func(t *testing.T) {
		resetLedger(t)
		mustCreateBudget(t, `{"category":"еда","limit":2000}`)
		checkResponse(t, doRequest(t, http.MethodPost, "/api/transactions", validTransaction), http.StatusCreated)

		rec := doRequest(t, http.MethodPost, "/api/transactions", validTransaction)
		checkResponse(t, rec, http.StatusConflict)

		want := errorResponse{Error: "budget exceeded"}
		if got := decodeResponse[errorResponse](t, rec); got != want {
			t.Errorf("body = %+v, want %+v", got, want)
		}
		transactions, err := testClient.ListTransactions(context.Background(), &emptypb.Empty{})
		if err != nil {
			t.Fatalf("Service.ListTransactions() error = %v, want nil", err)
		}
		if got := len(transactions.Transactions); got != 1 {
			t.Errorf("len(Service.ListTransactions()) = %d, want 1", got)
		}
	})

	badRequests := []struct {
		name string
		body string
	}{
		{name: "bad_json", body: `{"amount":1500,`},
		{name: "invalid_date", body: `{"amount":1500,"category":"еда","date":"26.10.2026"}`},
		{name: "zero_amount", body: `{"amount":0,"category":"еда","date":"2026-10-26"}`},
		{name: "empty_category", body: `{"amount":1500,"category":"","date":"2026-10-26"}`},
		{name: "missing_date", body: `{"amount":1500,"category":"еда"}`},
	}
	for _, tt := range badRequests {
		t.Run(tt.name, func(t *testing.T) {
			rec := doRequest(t, http.MethodPost, "/api/transactions", tt.body)
			checkError(t, rec, http.StatusBadRequest)
		})
	}
}

func TestReportSummaryAPI(t *testing.T) {
	t.Run("ok", func(t *testing.T) {
		resetLedger(t)
		checkResponse(t, doRequest(t, http.MethodPost, "/api/transactions",
			`{"amount":1500,"category":"еда","date":"2026-10-26"}`), http.StatusCreated)
		checkResponse(t, doRequest(t, http.MethodPost, "/api/transactions",
			`{"amount":300,"category":"транспорт","date":"2026-10-27"}`), http.StatusCreated)
		checkResponse(t, doRequest(t, http.MethodPost, "/api/transactions",
			`{"amount":700,"category":"еда","date":"2026-11-05"}`), http.StatusCreated)

		rec := doRequest(t, http.MethodGet, "/api/reports/summary?from=2026-10-01&to=2026-10-31", "")
		checkResponse(t, rec, http.StatusOK)

		got := decodeResponse[ReportSummaryResponse](t, rec)
		want := ReportSummaryResponse{
			From: "2026-10-01",
			To:   "2026-10-31",
			Categories: []CategorySummaryResponse{
				{Category: "еда", Total: 1500},
				{Category: "транспорт", Total: 300},
			},
			Total: 1800,
		}
		if got.From != want.From || got.To != want.To || got.Total != want.Total || !slices.Equal(got.Categories, want.Categories) {
			t.Errorf("body = %+v, want %+v", got, want)
		}
	})

	badRequests := []struct {
		name  string
		query string
	}{
		{name: "missing_from", query: "?to=2026-10-31"},
		{name: "missing_to", query: "?from=2026-10-01"},
		{name: "invalid_date", query: "?from=01.10.2026&to=2026-10-31"},
		{name: "from_after_to", query: "?from=2026-10-31&to=2026-10-01"},
	}
	for _, tt := range badRequests {
		t.Run(tt.name, func(t *testing.T) {
			rec := doRequest(t, http.MethodGet, "/api/reports/summary"+tt.query, "")
			checkError(t, rec, http.StatusBadRequest)
		})
	}
}

func resetLedger(t *testing.T) {
	t.Helper()

	if os.Getenv("TEST_DATABASE_URL") == "" {
		t.Skip("TEST_DATABASE_URL не задана, тест с БД пропущен")
	}

	mustResetLedger(t)
	t.Cleanup(func() { mustResetLedger(t) })
}

func mustResetLedger(t *testing.T) {
	t.Helper()

	if _, err := fixture.Exec("TRUNCATE expenses, budgets RESTART IDENTITY"); err != nil {
		t.Fatalf("ledger.Reset() error = %v, want nil", err)
	}
}

func mustCreateBudget(t *testing.T, body string) {
	t.Helper()

	checkResponse(t, doRequest(t, http.MethodPost, "/api/budgets", body), http.StatusCreated)
}

func doRequest(t *testing.T, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest(method, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	NewRouter(testClient, DefaultRequestTimeout).ServeHTTP(rec, req)
	return rec
}

// Ошибки ответа Ledger проверяются без подключения к тестовой БД.
type validationService struct{ pb.LedgerServiceClient }

func (validationService) SetBudget(context.Context, *pb.CreateBudgetRequest, ...grpc.CallOption) (*pb.Budget, error) {
	return nil, status.Error(codes.InvalidArgument, "некорректный бюджет")
}
func (validationService) AddTransaction(context.Context, *pb.CreateTransactionRequest, ...grpc.CallOption) (*pb.Transaction, error) {
	return nil, status.Error(codes.InvalidArgument, "некорректная транзакция")
}

func checkResponse(t *testing.T, rec *httptest.ResponseRecorder, wantStatus int) {
	t.Helper()

	if rec.Code != wantStatus {
		t.Fatalf("status = %d, want %d, body: %s", rec.Code, wantStatus, rec.Body)
	}
	if got := rec.Header().Get("Content-Type"); got != jsonContentType {
		t.Errorf("Content-Type = %q, want %q", got, jsonContentType)
	}
}

func checkError(t *testing.T, rec *httptest.ResponseRecorder, wantStatus int) {
	t.Helper()

	checkResponse(t, rec, wantStatus)
	if got := decodeResponse[errorResponse](t, rec); got.Error == "" {
		t.Errorf("body = %s, want non-empty error", rec.Body)
	}
}

func decodeResponse[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()

	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("не удалось разобрать JSON ответа %q: %v", rec.Body, err)
	}
	return v
}
