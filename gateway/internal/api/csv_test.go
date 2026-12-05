package api

import (
	"encoding/csv"
	"net/http"
	"slices"
	"strings"
	"testing"
)

func TestCSVImportSummaryAndExport(t *testing.T) {
	resetLedger(t)
	mustCreateBudget(t, `{"category":"еда","limit":100}`)
	body := "amount,category,description,date\n25,еда,\"чай, кофе\",2026-01-02\nошибка,еда,,2026-01-02\n5,еда,,bad\n"
	rec := doRequest(t, http.MethodPost, "/api/transactions/import.csv", body)
	checkResponse(t, rec, 200)
	summary := decodeResponse[ImportSummaryResponse](t, rec)
	if summary.Accepted != 1 || summary.Rejected != 2 || len(summary.Errors) != 2 || summary.Errors[0].Index != 1 || summary.Errors[1].Index != 2 {
		t.Fatalf("summary=%+v", summary)
	}

	rec = doRequest(t, http.MethodGet, "/api/reports/summary?from=2026-01-01&to=2026-01-31", "")
	report := decodeResponse[ReportSummaryResponse](t, rec)
	if len(report.Categories) != 1 || report.Categories[0].BudgetPercent == nil || *report.Categories[0].BudgetPercent != 25 || report.Total != 25 {
		t.Fatalf("report=%+v", report)
	}

	rec = doRequest(t, http.MethodGet, "/api/transactions/export.csv", "")
	if rec.Code != 200 || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/csv") {
		t.Fatalf("export=%d %s", rec.Code, rec.Body)
	}
	rows, err := csv.NewReader(rec.Body).ReadAll()
	if err != nil || len(rows) != 2 || !slices.Equal(rows[1], []string{"25.00", "еда", "чай, кофе", "2026-01-02"}) {
		t.Fatalf("rows=%v err=%v", rows, err)
	}
}
