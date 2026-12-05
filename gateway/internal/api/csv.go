package api

import (
	pb "gateway/ledger/v1"
	"google.golang.org/protobuf/types/known/emptypb"
	"io"
	"net/http"
)

func (h handlers) exportCSV(w http.ResponseWriter, r *http.Request) {
	file, err := h.client.ExportCSV(r.Context(), &emptypb.Empty{})
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="transactions.csv"`)
	w.Write(file.Data)
}

func (h handlers) importCSV(w http.ResponseWriter, r *http.Request) {
	workers, err := parseImportWorkers(r.URL.Query())
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 8<<20))
	if err != nil {
		writeError(w, 400, "не удалось прочитать CSV (максимум 8 МиБ)")
		return
	}
	summary, err := h.client.ImportCSV(r.Context(), &pb.ImportCSVRequest{Data: data, Workers: int32(workers)})
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, newImportSummaryResponse(summary))
}
