package server

import (
	"context"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"testing"
)

func TestRecoverUnaryPanic(t *testing.T) {
	cases := []struct {
		name       string
		panicValue bool
		code       codes.Code
	}{{"panic", true, codes.Internal}, {"success", false, codes.OK}}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			_, err := recoverUnaryPanic(context.Background(), nil, &grpc.UnaryServerInfo{}, func(context.Context, interface{}) (interface{}, error) {
				if tt.panicValue {
					panic("private detail")
				}
				return "ok", nil
			})
			if status.Code(err) != tt.code {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}
