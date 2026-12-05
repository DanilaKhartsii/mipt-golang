package rpc

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"io"
	"slices"
	"strconv"
	"time"
	"unicode/utf8"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
	pb "ledger/ledger/v1"
)

var columns = []string{"amount", "category", "description", "date"}

func (s Server) ExportCSV(ctx context.Context, _ *emptypb.Empty) (*pb.CSVFile, error) {
	rows, err := s.Service.ListTransactions(ctx)
	if err != nil {
		return nil, serviceError(err)
	}
	var out bytes.Buffer
	writer := csv.NewWriter(&out)
	if err := writer.Write(columns); err != nil {
		return nil, serviceError(err)
	}
	for _, tx := range rows {
		if err := ctx.Err(); err != nil {
			return nil, serviceError(err)
		}
		if err := writer.Write([]string{strconv.FormatFloat(tx.Amount, 'f', 2, 64), tx.Category, tx.Description, tx.Date.Format(time.DateOnly)}); err != nil {
			return nil, serviceError(err)
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return nil, serviceError(err)
	}
	return &pb.CSVFile{Data: out.Bytes()}, nil
}

func (s Server) ImportCSV(ctx context.Context, req *pb.ImportCSVRequest) (*pb.ImportTransactionsResponse, error) {
	if !utf8.Valid(req.Data) {
		return nil, status.Error(codes.InvalidArgument, "ожидается CSV в UTF-8")
	}
	reader := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(req.Data, []byte{0xef, 0xbb, 0xbf})))
	header, err := reader.Read()
	if err != nil || !slices.Equal(header, columns) {
		return nil, status.Error(codes.InvalidArgument, "ожидаются столбцы amount,category,description,date")
	}
	batch := &pb.ImportTransactionsRequest{Workers: req.Workers}
	var indices []int32
	var invalid []*pb.ImportError
	for i := int32(0); ; i++ {
		if err := ctx.Err(); err != nil {
			return nil, serviceError(err)
		}
		row, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if errors.Is(err, csv.ErrFieldCount) {
			invalid = append(invalid, &pb.ImportError{Index: i, Error: "неверное количество столбцов"})
			continue
		}
		if err != nil {
			return nil, status.Errorf(codes.InvalidArgument, "некорректный CSV: %v", err)
		}
		amount, err := strconv.ParseFloat(row[0], 64)
		if err != nil {
			invalid = append(invalid, &pb.ImportError{Index: i, Error: "некорректная сумма"})
			continue
		}
		batch.Transactions = append(batch.Transactions, &pb.CreateTransactionRequest{Amount: amount, Category: row[1], Description: row[2], Date: row[3]})
		indices = append(indices, i)
	}
	summary, err := s.ImportTransactions(ctx, batch)
	if err != nil {
		return nil, err
	}
	for _, item := range summary.Errors {
		item.Index = indices[item.Index]
	}
	summary.Errors = append(summary.Errors, invalid...)
	summary.Rejected += int64(len(invalid))
	return summary, nil
}
