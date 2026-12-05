package api

import (
	"net/http"
	"strings"
	"time"

	pb "gateway/ledger/v1"
	"google.golang.org/protobuf/types/known/emptypb"
)

type handlers struct{ client pb.LedgerServiceClient }

func (h handlers) createTransaction(w http.ResponseWriter, r *http.Request) {
	var req CreateTransactionRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	created, err := h.client.AddTransaction(r.Context(), req.message())
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, newTransactionResponse(created))
}

func (h handlers) listTransactions(w http.ResponseWriter, r *http.Request) {
	transactions, err := h.client.ListTransactions(r.Context(), &emptypb.Empty{})
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	result := make([]TransactionResponse, 0, len(transactions.Transactions))
	for _, tx := range transactions.Transactions {
		result = append(result, newTransactionResponse(tx))
	}
	writeJSON(w, http.StatusOK, result)
}

func (h handlers) importTransactions(w http.ResponseWriter, r *http.Request) {
	workers, err := parseImportWorkers(r.URL.Query())
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var req []CreateTransactionRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req == nil {
		writeError(w, http.StatusBadRequest, "тело запроса должно быть JSON-массивом транзакций")
		return
	}

	batch := &pb.ImportTransactionsRequest{Workers: int32(workers), Transactions: make([]*pb.CreateTransactionRequest, 0, len(req))}
	for _, item := range req {
		if r.Context().Err() != nil {
			writeRequestTimeout(w)
			return
		}
		batch.Transactions = append(batch.Transactions, item.message())
	}
	summary, err := h.client.ImportTransactions(r.Context(), batch)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, newImportSummaryResponse(summary))
}

func (h handlers) createBudget(w http.ResponseWriter, r *http.Request) {
	var req CreateBudgetRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	b, err := h.client.SetBudget(r.Context(), &pb.CreateBudgetRequest{Category: req.Category, Limit: req.Limit})
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, BudgetResponse{Category: b.Category, Limit: b.Limit})
}

func (h handlers) listBudgets(w http.ResponseWriter, r *http.Request) {
	budgets, err := h.client.ListBudgets(r.Context(), &emptypb.Empty{})
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	result := make([]BudgetResponse, 0, len(budgets.Budgets))
	for _, b := range budgets.Budgets {
		result = append(result, BudgetResponse{Category: b.Category, Limit: b.Limit})
	}
	writeJSON(w, http.StatusOK, result)
}

func (h handlers) reportSummary(w http.ResponseWriter, r *http.Request) {
	from, to, err := parseReportPeriod(r.URL.Query())
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	report, err := h.client.GetReportSummary(r.Context(), &pb.ReportSummaryRequest{From: from.Format(time.DateOnly), To: to.Format(time.DateOnly)})
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, newReportSummaryResponse(from, to, report))
}

func ping(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"message": "pong"})
}

func notFound(w http.ResponseWriter, _ *http.Request) {
	writeError(w, http.StatusNotFound, "not found")
}

func methodNotAllowed(allowed ...string) http.HandlerFunc {
	allow := strings.Join(allowed, ", ")
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Allow", allow)
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}
