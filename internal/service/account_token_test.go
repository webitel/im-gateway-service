package service

import (
	"context"
	"io"
	"log/slog"
	"slices"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"

	"github.com/webitel/im-gateway-service/internal/service/dto"
)

// fakeTokenAuth stubs the im-account-service Account API; only Token is used.
type fakeTokenAuth struct {
	accountAuthClient

	header metadata.MD
}

func (f *fakeTokenAuth) Token(ctx context.Context, _ *dto.TokenRequest, _ ...grpc.CallOption) (*dto.Authorization, error) {
	f.header, _ = metadata.FromOutgoingContext(ctx)

	return &dto.Authorization{}, nil
}

func TestToken_DropsJWTPayloadHeader(t *testing.T) {
	client := &fakeTokenAuth{}
	s := &AccountService{logger: slog.New(slog.NewTextHandler(io.Discard, nil)), client: client}

	_, err := s.Token(t.Context(), &dto.TokenRequest{Headers: metadata.Pairs(
		xJwtPayloadHeader, "from-request",
		"x-webitel-client", "app-1",
	)})
	if err != nil {
		t.Fatalf("Token: %v", err)
	}

	if got := client.header.Get(xJwtPayloadHeader); len(got) != 0 {
		t.Errorf("payload = %v, want none", got)
	}

	if got := client.header.Get("x-webitel-client"); !slices.Equal(got, []string{"app-1"}) {
		t.Errorf("client = %v, want app-1", got)
	}
}
