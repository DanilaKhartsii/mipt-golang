package api

import (
	"context"
	"net/http"
	"strings"
	"time"

	pb "gateway/auth/v1"
	"gateway/internal/session"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

func WithAuth(next http.Handler, client pb.AuthServiceClient, tokens session.Tokens, timeout time.Duration) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("POST /api/auth/register", credentialsHandler(client.Register, http.StatusCreated, timeout))
	mux.Handle("POST /api/auth/login", credentialsHandler(client.Login, http.StatusOK, timeout))
	mux.Handle("/api/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scheme, raw, _ := strings.Cut(r.Header.Get("Authorization"), " ")
		_, err := tokens.Subject(raw)
		if !strings.EqualFold(scheme, "Bearer") || err != nil {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.Header().Set("WWW-Authenticate", "Bearer")
			writeError(w, http.StatusUnauthorized, "требуется действующий токен")
			return
		}
		ctx := metadata.AppendToOutgoingContext(r.Context(), "authorization", "Bearer "+raw)
		next.ServeHTTP(w, r.WithContext(ctx))
	}))
	mux.Handle("/", next)
	return mux
}

func credentialsHandler(call func(context.Context, *pb.Credentials, ...grpc.CallOption) (*pb.Session, error), success int, timeout time.Duration) http.Handler {
	return withJSONContentType(withTimeout(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Login    string `json:"login"`
			Password string `json:"password"`
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		if err := decodeJSON(r, &input); err != nil {
			writeError(w, http.StatusBadRequest, "некорректные данные для входа")
			return
		}
		result, err := call(r.Context(), &pb.Credentials{Login: input.Login, Password: input.Password})
		if err != nil {
			writeServiceError(w, r, err)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, success, map[string]string{"access_token": result.AccessToken, "token_type": "Bearer"})
	}), timeout))
}
