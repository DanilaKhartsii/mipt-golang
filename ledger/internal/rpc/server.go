package rpc

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
	"ledger"
	pb "ledger/ledger/v1"
)

type Server struct {
	pb.UnimplementedLedgerServiceServer
	Service ledger.Service
}

func serviceError(err error) error {
	var validation ledger.ValidationError
	switch {
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
		return status.FromContextError(err).Err()
	case errors.As(err, &validation):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, ledger.ErrBudgetExceeded):
		return status.Error(codes.FailedPrecondition, err.Error())
	default:
		log.Printf("Ledger: %v", err)
		return status.Error(codes.Internal, "internal server error")
	}
}

func transaction(req *pb.CreateTransactionRequest) (ledger.Transaction, error) {
	tx := ledger.Transaction{Amount: req.GetAmount(), Category: req.GetCategory(), Description: req.GetDescription()}
	if math.IsNaN(tx.Amount) || math.IsInf(tx.Amount, 0) {
		return tx, fmt.Errorf("сумма транзакции должна быть конечной")
	}
	if req.GetDate() != "" {
		date, err := time.Parse(time.DateOnly, req.Date)
		if err != nil {
			return tx, fmt.Errorf("дата транзакции должна быть в формате ГГГГ-ММ-ДД: %q", req.Date)
		}
		tx.Date = date
	}
	return tx, nil
}

func transactionMessage(tx ledger.Transaction) *pb.Transaction {
	return &pb.Transaction{Id: int64(tx.ID), Amount: tx.Amount, Category: tx.Category, Description: tx.Description, Date: tx.Date.Format(time.DateOnly)}
}

func (s Server) AddTransaction(ctx context.Context, req *pb.CreateTransactionRequest) (*pb.Transaction, error) {
	tx, err := transaction(req)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	created, err := s.Service.AddTransaction(ctx, tx)
	if err != nil {
		return nil, serviceError(err)
	}
	return transactionMessage(created), nil
}

func (s Server) ListTransactions(ctx context.Context, _ *emptypb.Empty) (*pb.ListTransactionsResponse, error) {
	items, err := s.Service.ListTransactions(ctx)
	if err != nil {
		return nil, serviceError(err)
	}
	result := new(pb.ListTransactionsResponse)
	for _, tx := range items {
		result.Transactions = append(result.Transactions, transactionMessage(tx))
	}
	return result, nil
}

func (s Server) SetBudget(ctx context.Context, req *pb.CreateBudgetRequest) (*pb.Budget, error) {
	if math.IsNaN(req.Limit) || math.IsInf(req.Limit, 0) {
		return nil, status.Error(codes.InvalidArgument, "лимит бюджета должен быть конечным")
	}
	b := ledger.Budget{Category: req.Category, Limit: req.Limit}
	if err := s.Service.SetBudget(ctx, b); err != nil {
		return nil, serviceError(err)
	}
	return &pb.Budget{Category: b.Category, Limit: b.Limit}, nil
}

func (s Server) ListBudgets(ctx context.Context, _ *emptypb.Empty) (*pb.ListBudgetsResponse, error) {
	items, err := s.Service.ListBudgets(ctx)
	if err != nil {
		return nil, serviceError(err)
	}
	result := new(pb.ListBudgetsResponse)
	for _, b := range items {
		result.Budgets = append(result.Budgets, &pb.Budget{Category: b.Category, Limit: b.Limit})
	}
	return result, nil
}

func (s Server) GetReportSummary(ctx context.Context, req *pb.ReportSummaryRequest) (*pb.ReportSummaryResponse, error) {
	from, errFrom := time.Parse(time.DateOnly, req.From)
	to, errTo := time.Parse(time.DateOnly, req.To)
	if errFrom != nil || errTo != nil || from.After(to) {
		return nil, status.Error(codes.InvalidArgument, "некорректный период отчёта")
	}
	report, err := s.Service.GetReportSummary(ctx, from, to)
	if err != nil {
		return nil, serviceError(err)
	}
	result := &pb.ReportSummaryResponse{Total: report.Total}
	for _, item := range report.Categories {
		result.Categories = append(result.Categories, &pb.CategorySummary{Category: item.Category, Total: item.Total, BudgetPercent: item.BudgetPercent})
	}
	return result, nil
}

func (s Server) ImportTransactions(ctx context.Context, req *pb.ImportTransactionsRequest) (*pb.ImportTransactionsResponse, error) {
	items := make([]ledger.Transaction, 0, len(req.Transactions))
	indices := make([]int32, 0, len(req.Transactions))
	result := new(pb.ImportTransactionsResponse)
	for i, item := range req.Transactions {
		if err := ctx.Err(); err != nil {
			return nil, serviceError(err)
		}
		tx, err := transaction(item)
		if err != nil {
			result.Errors = append(result.Errors, &pb.ImportError{Index: int32(i), Error: err.Error()})
			continue
		}
		items = append(items, tx)
		indices = append(indices, int32(i))
	}
	summary, err := s.Service.ImportTransactions(ctx, items, int(req.Workers))
	if err != nil {
		return nil, serviceError(err)
	}
	result.Accepted = summary.Accepted
	result.Rejected = summary.Rejected + int64(len(result.Errors))
	for _, item := range summary.Errors {
		result.Errors = append(result.Errors, &pb.ImportError{Index: indices[item.Index], Error: item.Error})
	}
	return result, nil
}
