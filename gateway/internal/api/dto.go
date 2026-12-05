package api

import (
	"cmp"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"time"

	pb "gateway/ledger/v1"
)

type CreateTransactionRequest struct {
	Amount      float64 `json:"amount"`
	Category    string  `json:"category"`
	Description string  `json:"description"`
	Date        string  `json:"date"`
}

type TransactionResponse struct {
	ID          int     `json:"id"`
	Amount      float64 `json:"amount"`
	Category    string  `json:"category"`
	Description string  `json:"description"`
	Date        string  `json:"date"`
}

type ImportErrorResponse struct {
	Index int    `json:"index"`
	Error string `json:"error"`
}

type ImportSummaryResponse struct {
	Accepted int64                 `json:"accepted"`
	Rejected int64                 `json:"rejected"`
	Errors   []ImportErrorResponse `json:"errors"`
}

type CreateBudgetRequest struct {
	Category string  `json:"category"`
	Limit    float64 `json:"limit"`
}

type BudgetResponse struct {
	Category string  `json:"category"`
	Limit    float64 `json:"limit"`
}

type CategorySummaryResponse struct {
	Category      string   `json:"category"`
	Total         float64  `json:"total"`
	BudgetPercent *float64 `json:"budget_percent"`
}

type ReportSummaryResponse struct {
	From       string                    `json:"from"`
	To         string                    `json:"to"`
	Categories []CategorySummaryResponse `json:"categories"`
	Total      float64                   `json:"total"`
}

func (r CreateTransactionRequest) message() *pb.CreateTransactionRequest {
	return &pb.CreateTransactionRequest{Amount: r.Amount, Category: r.Category, Description: r.Description, Date: r.Date}
}

func newTransactionResponse(tx *pb.Transaction) TransactionResponse {
	return TransactionResponse{ID: int(tx.Id), Amount: tx.Amount, Category: tx.Category, Description: tx.Description, Date: tx.Date}
}

const (
	defaultImportWorkers = 4
	maxImportWorkers     = 64
)

func parseImportWorkers(query url.Values) (int, error) {
	if !query.Has("workers") {
		return defaultImportWorkers, nil
	}
	workers, err := strconv.Atoi(query.Get("workers"))
	if err != nil || workers < 1 || workers > maxImportWorkers {
		return 0, fmt.Errorf("параметр workers должен быть целым числом от 1 до %d", maxImportWorkers)
	}
	return workers, nil
}

func newImportSummaryResponse(summary *pb.ImportTransactionsResponse) ImportSummaryResponse {
	result := ImportSummaryResponse{Accepted: summary.Accepted, Rejected: summary.Rejected, Errors: make([]ImportErrorResponse, 0, len(summary.Errors))}
	for _, e := range summary.Errors {
		result.Errors = append(result.Errors, ImportErrorResponse{Index: int(e.Index), Error: e.Error})
	}
	slices.SortFunc(result.Errors, func(a, b ImportErrorResponse) int { return cmp.Compare(a.Index, b.Index) })
	return result
}

// parseReportPeriod читает обязательные параметры from и to в формате ГГГГ-ММ-ДД.
func parseReportPeriod(query url.Values) (time.Time, time.Time, error) {
	from, err := parseQueryDate(query, "from")
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	to, err := parseQueryDate(query, "to")
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	if from.After(to) {
		return time.Time{}, time.Time{}, errors.New("начало периода from не может быть позже конца периода to")
	}
	return from, to, nil
}

func parseQueryDate(query url.Values, name string) (time.Time, error) {
	value := query.Get(name)
	if value == "" {
		return time.Time{}, fmt.Errorf("не указан параметр %s", name)
	}

	date, err := time.Parse(time.DateOnly, value)
	if err != nil {
		return time.Time{}, fmt.Errorf("параметр %s должен быть в формате ГГГГ-ММ-ДД: %q", name, value)
	}
	return date, nil
}

func newReportSummaryResponse(from, to time.Time, report *pb.ReportSummaryResponse) ReportSummaryResponse {
	categories := make([]CategorySummaryResponse, 0, len(report.Categories))
	for _, s := range report.Categories {
		categories = append(categories, CategorySummaryResponse{
			Category: s.Category,
			Total:    s.Total, BudgetPercent: s.BudgetPercent,
		})
	}

	return ReportSummaryResponse{
		From:       from.Format(time.DateOnly),
		To:         to.Format(time.DateOnly),
		Categories: categories,
		Total:      report.Total,
	}
}
