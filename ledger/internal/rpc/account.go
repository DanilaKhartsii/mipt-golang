package rpc

import (
	"context"
	"github.com/golang-jwt/jwt/v5"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"ledger/internal/domain"
	"strconv"
	"strings"
)

func AccountContext(secret []byte) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, _ *grpc.UnaryServerInfo, next grpc.UnaryHandler) (any, error) {
		headers := metadata.ValueFromIncomingContext(ctx, "authorization")
		if len(headers) != 1 {
			return nil, status.Error(codes.Unauthenticated, "требуется токен")
		}
		raw, ok := strings.CutPrefix(headers[0], "Bearer ")
		if !ok {
			return nil, status.Error(codes.Unauthenticated, "требуется Bearer-токен")
		}
		claims := new(jwt.RegisteredClaims)
		_, err := jwt.ParseWithClaims(raw, claims, func(*jwt.Token) (any, error) { return secret, nil }, jwt.WithValidMethods([]string{"HS256"}), jwt.WithIssuer("cashcraft-auth"), jwt.WithAudience("cashcraft-gateway"), jwt.WithExpirationRequired())
		if err != nil {
			return nil, status.Error(codes.Unauthenticated, "недействительный токен")
		}
		id, err := strconv.ParseInt(claims.Subject, 10, 64)
		if err != nil || id <= 0 {
			return nil, status.Error(codes.Unauthenticated, "некорректный пользователь")
		}
		return next(domain.WithAccount(ctx, id), req)
	}
}
