package accounts

import (
	"context"
	"errors"
	"strings"

	"gateway/internal/session"
	"golang.org/x/crypto/bcrypt"
)

var (
	ErrInvalid   = errors.New("нужны логин до 128 байт и пароль от 8 до 72 байт")
	ErrDuplicate = errors.New("логин занят")
	ErrLogin     = errors.New("неверный логин или пароль")
)

type Repository interface {
	Create(context.Context, string, []byte) (int64, error)
	Find(context.Context, string) (id int64, hash []byte, err error)
}

type Service struct {
	repo   Repository
	tokens session.Tokens
	dummy  []byte
}

func New(repo Repository, tokens session.Tokens) (*Service, error) {
	dummy, err := bcrypt.GenerateFromPassword([]byte("unused"), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	return &Service{repo: repo, tokens: tokens, dummy: dummy}, nil
}

func credentials(login, password string) (string, error) {
	name := strings.ToLower(strings.TrimSpace(login))
	if name == "" || len(name) > 128 || len(password) < 8 || len(password) > 72 {
		return "", ErrInvalid
	}
	return name, nil
}

func (s *Service) Register(ctx context.Context, login, password string) (string, error) {
	name, err := credentials(login, password)
	if err != nil {
		return "", err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	id, err := s.repo.Create(ctx, name, hash)
	if err != nil {
		return "", err
	}
	return s.tokens.Issue(id)
}

func (s *Service) Login(ctx context.Context, login, password string) (string, error) {
	name, err := credentials(login, password)
	if err != nil {
		return "", err
	}
	id, hash, err := s.repo.Find(ctx, name)
	if err != nil {
		return "", err
	}
	if id == 0 {
		hash = s.dummy
	}
	if bcrypt.CompareHashAndPassword(hash, []byte(password)) != nil || id == 0 {
		return "", ErrLogin
	}
	return s.tokens.Issue(id)
}
