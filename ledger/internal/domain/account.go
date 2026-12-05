package domain

import "context"

type accountKey struct{}

func WithAccount(ctx context.Context, id int64) context.Context {
	return context.WithValue(ctx, accountKey{}, id)
}

// Account возвращает nil для существующих записей без владельца.
// На входе gRPC допускаются только контексты с положительным ID.
func Account(ctx context.Context) *int64 {
	id, ok := ctx.Value(accountKey{}).(int64)
	if !ok {
		return nil
	}
	return &id
}
