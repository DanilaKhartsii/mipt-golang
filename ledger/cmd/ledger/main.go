package main

import (
	"cmp"
	"context"
	"errors"
	"log"
	"math"
	"net"
	"os"

	"google.golang.org/grpc"
	"ledger"
	"ledger/internal/rpc"
	pb "ledger/ledger/v1"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	secret := []byte(os.Getenv("JWT_SECRET"))
	if len(secret) < 32 {
		return errors.New("JWT_SECRET должен содержать минимум 32 байта")
	}
	svc, closeFn, err := ledger.NewService(context.Background())
	if err != nil {
		return err
	}
	defer closeFn()
	listener, err := net.Listen("tcp", net.JoinHostPort("0.0.0.0", cmp.Or(os.Getenv("LEDGER_PORT"), "50051")))
	if err != nil {
		return err
	}
	server := grpc.NewServer(grpc.UnaryInterceptor(rpc.AccountContext(secret)), grpc.MaxRecvMsgSize(math.MaxInt32))
	pb.RegisterLedgerServiceServer(server, rpc.Server{Service: svc})
	log.Printf("Ledger: gRPC слушает %s", listener.Addr())
	return server.Serve(listener)
}
