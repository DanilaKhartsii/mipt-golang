package main

import (
	"cmp"
	"context"
	"fmt"
	"log"
	"math"
	"net"
	"net/http"
	"os"
	"time"

	"gateway/internal/api"
	"gateway/internal/web"
	pb "gateway/ledger/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/connectivity"
	"google.golang.org/grpc/credentials/insecure"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	timeout, err := requestTimeoutFromEnv()
	if err != nil {
		return err
	}
	target := cmp.Or(os.Getenv("LEDGER_ADDR"), "localhost:50051")
	conn, err := grpc.NewClient(target,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithDefaultCallOptions(grpc.MaxCallRecvMsgSize(math.MaxInt32)),
	)
	if err != nil {
		return err
	}
	defer conn.Close()
	conn.Connect()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for state := conn.GetState(); state != connectivity.Ready; state = conn.GetState() {
		if !conn.WaitForStateChange(ctx, state) {
			return fmt.Errorf("подключение к Ledger %s: %w", target, ctx.Err())
		}
	}
	log.Printf("Gateway: подключение к Ledger %s установлено", target)
	addr := net.JoinHostPort("", cmp.Or(os.Getenv("GATEWAY_PORT"), "8080"))
	log.Printf("Gateway service started on %s (request timeout: %s)", addr, timeout)
	return http.ListenAndServe(addr, web.NewRouter(api.NewRouter(pb.NewLedgerServiceClient(conn), timeout)))
}

func requestTimeoutFromEnv() (time.Duration, error) {
	value := os.Getenv("REQUEST_TIMEOUT")
	if value == "" {
		return api.DefaultRequestTimeout, nil
	}
	timeout, err := time.ParseDuration(value)
	if err != nil || timeout <= 0 {
		return 0, fmt.Errorf("REQUEST_TIMEOUT должна быть положительной длительностью, например 2s или 50ms: %q", value)
	}
	return timeout, nil
}
