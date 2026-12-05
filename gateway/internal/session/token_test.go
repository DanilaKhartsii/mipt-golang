package session

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func TestAccessTokens(t *testing.T) {
	t.Setenv("JWT_SECRET", "local-test-signing-key-with-at-least-32-bytes")
	tokens, err := FromEnv()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := tokens.Issue(42)
	if err != nil {
		t.Fatal(err)
	}
	if sub, err := tokens.Subject(raw); err != nil || sub != "42" {
		t.Fatalf("subject=%q err=%v", sub, err)
	}
	for _, test := range []struct {
		name       string
		method     jwt.SigningMethod
		key        []byte
		expiration *jwt.NumericDate
		issuer     string
	}{
		{"expired", jwt.SigningMethodHS256, tokens.key, jwt.NewNumericDate(time.Now().Add(-time.Hour)), "cashcraft-auth"},
		{"missing expiration", jwt.SigningMethodHS256, tokens.key, nil, "cashcraft-auth"},
		{"issuer", jwt.SigningMethodHS256, tokens.key, jwt.NewNumericDate(time.Now().Add(time.Hour)), "another-service"},
		{"algorithm", jwt.SigningMethodHS384, tokens.key, jwt.NewNumericDate(time.Now().Add(time.Hour)), "cashcraft-auth"},
		{"signature", jwt.SigningMethodHS256, []byte("different-test-key"), jwt.NewNumericDate(time.Now().Add(time.Hour)), "cashcraft-auth"},
	} {
		t.Run(test.name, func(t *testing.T) {
			claims := jwt.RegisteredClaims{Issuer: test.issuer, Audience: jwt.ClaimStrings{"cashcraft-gateway"}, Subject: "42", ExpiresAt: test.expiration}
			raw, err := jwt.NewWithClaims(test.method, claims).SignedString(test.key)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := tokens.Subject(raw); err == nil {
				t.Fatal("принят недействительный токен")
			}
		})
	}
}
