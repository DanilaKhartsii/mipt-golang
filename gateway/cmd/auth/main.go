package main

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"log"
	"net"
	"os"

	"time"

	pb "gateway/auth/v1"
	"gateway/internal/accounts"
	"gateway/internal/session"
	_ "github.com/jackc/pgx/v5/stdlib"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type server struct {
	pb.UnimplementedAuthServiceServer
	service *accounts.Service
}

func result(token string, err error) (*pb.Session, error) {
	switch {
	case err == nil:
		return &pb.Session{AccessToken: token}, nil
	case errors.Is(err, accounts.ErrInvalid):
		return nil, status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, accounts.ErrLogin):
		return nil, status.Error(codes.Unauthenticated, err.Error())
	case errors.Is(err, accounts.ErrDuplicate):
		return nil, status.Error(codes.AlreadyExists, err.Error())
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return nil, status.FromContextError(err).Err()
	default:
		return nil, status.Error(codes.Internal, "ошибка сервиса Auth")
	}
}

func (s server) Register(ctx context.Context, req *pb.Credentials) (*pb.Session, error) {
	return result(s.service.Register(ctx, req.Login, req.Password))
}
func (s server) Login(ctx context.Context, req *pb.Credentials) (*pb.Session, error) {
	return result(s.service.Login(ctx, req.Login, req.Password))
}

func main() {
	tokens, err := session.FromEnv()
	if err != nil {
		log.Fatal(err)
	}
	db, err := sql.Open("pgx", os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal("ошибка конфигурации БД")
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	err = db.PingContext(ctx)
	cancel()
	if err != nil {
		log.Fatal("Auth: БД недоступна")
	}
	svc, err := accounts.New(accounts.Postgres{DB: db}, tokens)
	if err != nil {
		log.Fatal(err)
	}
	listener, err := net.Listen("tcp", ":"+cmp.Or(os.Getenv("AUTH_PORT"), "50052"))
	if err != nil {
		log.Fatal(err)
	}
	grpcServer := grpc.NewServer()
	pb.RegisterAuthServiceServer(grpcServer, server{service: svc})
	log.Printf("Auth: gRPC слушает %s", listener.Addr())
	if err := grpcServer.Serve(listener); err != nil {
		log.Fatal(err)
	}
}
