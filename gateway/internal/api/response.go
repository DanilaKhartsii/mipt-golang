package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type errorResponse struct {
	Error string `json:"error"`
}

func decodeJSON(r *http.Request, v any) error {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(v); err != nil {
		return fmt.Errorf("некорректный JSON в теле запроса: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("не удалось записать ответ: %v", err)
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, errorResponse{Error: message})
}

func writeRequestTimeout(w http.ResponseWriter) {
	writeError(w, http.StatusGatewayTimeout, "request timed out or canceled")
}

func writeServiceError(w http.ResponseWriter, r *http.Request, err error) {
	if r.Context().Err() != nil || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		writeRequestTimeout(w)
		return
	}
	switch status.Code(err) {
	case codes.Unauthenticated:
		writeError(w, http.StatusUnauthorized, status.Convert(err).Message())
	case codes.AlreadyExists:
		writeError(w, http.StatusConflict, status.Convert(err).Message())
	case codes.InvalidArgument:
		writeError(w, http.StatusBadRequest, status.Convert(err).Message())
	case codes.Aborted, codes.FailedPrecondition:
		writeError(w, http.StatusConflict, "budget exceeded")
	case codes.DeadlineExceeded:
		writeRequestTimeout(w)
	default:
		log.Printf("Ledger RPC: %v", err)
		writeError(w, http.StatusInternalServerError, "internal server error")
	}
}
