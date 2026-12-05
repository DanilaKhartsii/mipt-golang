package session

import (
	"errors"
	"os"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

type Tokens struct{ key []byte }

func FromEnv() (Tokens, error) {
	key := os.Getenv("JWT_SECRET")
	if len(key) < 32 {
		return Tokens{}, errors.New("JWT_SECRET должен содержать минимум 32 байта")
	}
	return Tokens{key: []byte(key)}, nil
}

func (t Tokens) Issue(id int64) (string, error) {
	now := time.Now()
	claims := jwt.RegisteredClaims{Issuer: "cashcraft-auth", Audience: jwt.ClaimStrings{"cashcraft-gateway"}, Subject: strconv.FormatInt(id, 10), IssuedAt: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(now.Add(time.Hour))}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(t.key)
}

func (t Tokens) Subject(raw string) (string, error) {
	claims := new(jwt.RegisteredClaims)
	_, err := jwt.ParseWithClaims(raw, claims, func(_ *jwt.Token) (any, error) { return t.key, nil }, jwt.WithValidMethods([]string{"HS256"}), jwt.WithIssuer("cashcraft-auth"), jwt.WithAudience("cashcraft-gateway"), jwt.WithExpirationRequired())
	if err != nil {
		return "", err
	}
	id, err := strconv.ParseInt(claims.Subject, 10, 64)
	if err != nil || id <= 0 {
		return "", errors.New("некорректный пользователь")
	}
	return claims.Subject, nil
}
