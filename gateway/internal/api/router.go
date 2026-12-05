package api

import (
	"net/http"
	"time"

	pb "gateway/ledger/v1"
)

const apiPrefix = "/api"

func NewRouter(client pb.LedgerServiceClient, timeout time.Duration) http.Handler {
	h := handlers{client: client}
	api := http.NewServeMux()
	api.HandleFunc("POST /transactions/import.csv", h.importCSV)
	api.HandleFunc("GET /transactions/export.csv", h.exportCSV)
	api.HandleFunc("POST /transactions", h.createTransaction)
	api.HandleFunc("GET /transactions", h.listTransactions)
	api.HandleFunc("/transactions", methodNotAllowed(http.MethodGet, http.MethodPost))
	api.HandleFunc("POST /transactions/bulk", h.importTransactions)
	api.HandleFunc("/transactions/bulk", methodNotAllowed(http.MethodPost))
	api.HandleFunc("POST /budgets", h.createBudget)
	api.HandleFunc("GET /budgets", h.listBudgets)
	api.HandleFunc("/budgets", methodNotAllowed(http.MethodGet, http.MethodPost))
	api.HandleFunc("GET /reports/summary", h.reportSummary)
	api.HandleFunc("/reports/summary", methodNotAllowed(http.MethodGet))
	api.HandleFunc("/", notFound)

	mux := http.NewServeMux()
	mux.Handle(apiPrefix+"/", http.StripPrefix(apiPrefix, api))
	mux.HandleFunc("GET /ping", ping)
	mux.HandleFunc("/", notFound)

	return withLogging(withJSONContentType(withTimeout(mux, timeout)))
}
