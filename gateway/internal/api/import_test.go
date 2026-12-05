package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	pb "gateway/ledger/v1"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/emptypb"
)

type importService struct {
	validationService
	importTransactions func(context.Context, *pb.ImportTransactionsRequest) (*pb.ImportTransactionsResponse, error)
}

func (s importService) ImportTransactions(ctx context.Context, req *pb.ImportTransactionsRequest, _ ...grpc.CallOption) (*pb.ImportTransactionsResponse, error) {
	return s.importTransactions(ctx, req)
}

func TestImportAPIMapsOriginalIndices(t *testing.T) {
	for _, query := range []string{"", "?workers=1", "?workers=64"} {
		t.Run(query, func(t *testing.T) {
			wantWorkers := int32(4)
			if query == "?workers=1" {
				wantWorkers = 1
			} else if query == "?workers=64" {
				wantWorkers = 64
			}
			type contextKey struct{}
			svc := importService{importTransactions: func(ctx context.Context, req *pb.ImportTransactionsRequest) (*pb.ImportTransactionsResponse, error) {
				if ctx.Value(contextKey{}) != "import" || req.Workers != wantWorkers {
					t.Errorf("workers=%d", req.Workers)
				}
				if len(req.Transactions) != 4 || req.Transactions[1].Description != "обед" || req.Transactions[0].Date != "не дата" {
					t.Errorf("transactions=%v", req.Transactions)
				}
				return &pb.ImportTransactionsResponse{Accepted: 1, Rejected: 3, Errors: []*pb.ImportError{{Index: 2, Error: "сумма"}, {Index: 0, Error: "дата"}, {Index: 3, Error: "дата"}}}, nil
			}}
			body := `[
				{"amount":1,"category":"еда","date":"не дата"},
				{"amount":10,"category":"еда","description":"обед","date":"2026-11-01"},
				{"amount":0,"category":"еда","date":"2026-11-01"},
				{"amount":1,"category":"еда","date":"2026-02-30"}
			]`
			req := httptest.NewRequest(http.MethodPost, "/api/transactions/bulk"+query, strings.NewReader(body))
			req = req.WithContext(context.WithValue(req.Context(), contextKey{}, "import"))
			rec := httptest.NewRecorder()
			NewRouter(svc, DefaultRequestTimeout).ServeHTTP(rec, req)
			checkResponse(t, rec, http.StatusOK)
			got := decodeResponse[ImportSummaryResponse](t, rec)
			if got.Accepted != 1 || got.Rejected != 3 || len(got.Errors) != 3 {
				t.Fatalf("response = %+v", got)
			}
			for i, index := range []int{0, 2, 3} {
				if got.Errors[i].Index != index || got.Errors[i].Error == "" {
					t.Errorf("Errors[%d] = %+v, want index %d and error", i, got.Errors[i], index)
				}
			}
		})
	}
}

func TestImportAPIEmptyAndAllRejected(t *testing.T) {
	for _, body := range []string{"[]", `[{"date":"invalid"}]`} {
		t.Run(body, func(t *testing.T) {
			svc := importService{importTransactions: func(_ context.Context, req *pb.ImportTransactionsRequest) (*pb.ImportTransactionsResponse, error) {
				if body == "[]" {
					if len(req.Transactions) != 0 {
						t.Error(req.Transactions)
					}
					return &pb.ImportTransactionsResponse{}, nil
				}
				if len(req.Transactions) != 1 || req.Transactions[0].Date != "invalid" {
					t.Error(req.Transactions)
				}
				return &pb.ImportTransactionsResponse{Rejected: 1, Errors: []*pb.ImportError{{Index: 0, Error: "дата"}}}, nil
			}}
			rec := httptest.NewRecorder()
			NewRouter(svc, DefaultRequestTimeout).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/transactions/bulk", strings.NewReader(body)))
			checkResponse(t, rec, http.StatusOK)
			got := decodeResponse[ImportSummaryResponse](t, rec)
			wantRejected := int64(0)
			if body != "[]" {
				wantRejected = 1
			}
			if got.Accepted != 0 || got.Rejected != wantRejected || got.Errors == nil || int64(len(got.Errors)) != wantRejected {
				t.Fatalf("response = %+v", got)
			}
		})
	}
}

func TestImportAPIBadRequests(t *testing.T) {
	tests := []struct {
		name  string
		query string
		body  string
	}{
		{name: "empty_body"},
		{name: "null", body: "null"},
		{name: "object", body: `{}`},
		{name: "invalid_json", body: `[{`},
		{name: "unknown_field", body: `[{"currency":"RUB"}]`},
		{name: "wrong_type", body: `[{"amount":"10"}]`},
		{name: "workers_empty", query: "?workers=", body: `[]`},
		{name: "workers_zero", query: "?workers=0", body: `[]`},
		{name: "workers_negative", query: "?workers=-1", body: `[]`},
		{name: "workers_fraction", query: "?workers=1.5", body: `[]`},
		{name: "workers_text", query: "?workers=many", body: `[]`},
		{name: "workers_limit", query: "?workers=65", body: `[]`},
		{name: "workers_overflow", query: "?workers=99999999999999999999999999", body: `[]`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			// nil-сервис подтверждает, что неверный запрос не вызывает Ledger.
			NewRouter(nil, DefaultRequestTimeout).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/transactions/bulk"+tt.query, strings.NewReader(tt.body)))
			checkError(t, rec, http.StatusBadRequest)
		})
	}
}

func TestImportAPIServiceErrors(t *testing.T) {
	for _, serviceErr := range []error{context.Canceled, context.DeadlineExceeded, errors.New("database failure")} {
		t.Run(serviceErr.Error(), func(t *testing.T) {
			svc := importService{importTransactions: func(context.Context, *pb.ImportTransactionsRequest) (*pb.ImportTransactionsResponse, error) {
				return nil, fmt.Errorf("import: %w", serviceErr)
			}}
			rec := httptest.NewRecorder()
			NewRouter(svc, DefaultRequestTimeout).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/transactions/bulk", strings.NewReader("[]")))
			status := http.StatusInternalServerError
			if errors.Is(serviceErr, context.Canceled) || errors.Is(serviceErr, context.DeadlineExceeded) {
				status = http.StatusGatewayTimeout
			}
			checkError(t, rec, status)
			if status == http.StatusGatewayTimeout && decodeResponse[errorResponse](t, rec).Error != "request timed out or canceled" {
				t.Fatalf("response = %s", rec.Body)
			}
		})
	}
}

func TestImportAPIMethodNotAllowed(t *testing.T) {
	rec := doRequest(t, http.MethodGet, "/api/transactions/bulk", "")
	checkError(t, rec, http.StatusMethodNotAllowed)
	if rec.Header().Get("Allow") != http.MethodPost {
		t.Fatalf("Allow = %q, want POST", rec.Header().Get("Allow"))
	}
}

func TestImportAPIWithDatabase(t *testing.T) {
	resetLedger(t)
	mustCreateBudget(t, `{"category":"еда","limit":100}`)
	rec := doRequest(t, http.MethodPost, "/api/transactions/bulk?workers=4", `[
		{"amount":1,"category":"еда","date":"invalid"},
		{"amount":100,"category":"еда","date":"2026-11-01"},
		{"amount":101,"category":"еда","date":"2026-11-01"},
		{"amount":0,"category":"еда","date":"2026-11-01"},
		{"amount":1000,"category":"транспорт","date":"2026-11-01"}
	]`)
	checkResponse(t, rec, http.StatusOK)
	got := decodeResponse[ImportSummaryResponse](t, rec)
	if got.Accepted != 2 || got.Rejected != 3 || len(got.Errors) != 3 {
		t.Fatalf("response = %+v", got)
	}
	for i, index := range []int{0, 2, 3} {
		if got.Errors[i].Index != index || got.Errors[i].Error == "" {
			t.Errorf("Errors[%d] = %+v, want index %d", i, got.Errors[i], index)
		}
	}
	transactions, err := testClient.ListTransactions(context.Background(), &emptypb.Empty{})
	if err != nil || len(transactions.Transactions) != 2 {
		t.Fatalf("ListTransactions() = %+v, %v", transactions, err)
	}
}
