package server

import (
	"context"
	"github.com/ca-risken/common/pkg/logging"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"runtime/debug"
)

func recoverUnaryPanic(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (resp any, err error) {
	defer func() {
		if recover() != nil {
			logging.NewLogger().Errorf(ctx, "RPC panic recovered: method=%s stack=%s", info.FullMethod, debug.Stack())
			resp = nil
			err = status.Error(codes.Internal, "internal server error")
		}
	}()
	return handler(ctx, req)
}
