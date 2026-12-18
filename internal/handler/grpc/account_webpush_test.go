package grpc

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	impb "github.com/webitel/im-gateway-service/gen/go/gateway/v1"
	"github.com/webitel/im-gateway-service/internal/service"
)

type keyAccounter struct {
	service.Accounter

	headers metadata.MD
	err     error
}

func (k *keyAccounter) GetWebPushKey(_ context.Context, headers metadata.MD) (*impb.GetWebPushKeyResponse, error) {
	k.headers = headers

	if k.err != nil {
		return nil, k.err
	}

	return &impb.GetWebPushKeyResponse{PublicKey: "BPublicKey"}, nil
}

func newKeyHandler(a service.Accounter) *AccountService {
	return &AccountService{logger: slog.New(slog.NewTextHandler(io.Discard, nil)), accounter: a}
}

// AC-S9-1: handler hands the incoming headers to the service and returns the key.
func TestGetWebPushKey_Handler(t *testing.T) {
	acc := &keyAccounter{}
	ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs("x-webitel-access", "tok"))

	res, err := newKeyHandler(acc).GetWebPushKey(ctx, &impb.GetWebPushKeyRequest{})
	if err != nil {
		t.Fatalf("GetWebPushKey: %v", err)
	}

	if res.GetPublicKey() != "BPublicKey" {
		t.Fatalf("public key = %q, want BPublicKey", res.GetPublicKey())
	}

	if got := acc.headers.Get("x-webitel-access"); len(got) != 1 || got[0] != "tok" {
		t.Fatalf("headers = %v, want access tok", acc.headers)
	}
}

// AC-S9-2: a request without metadata is rejected before reaching account.
func TestGetWebPushKey_HandlerNoHeaders(t *testing.T) {
	acc := &keyAccounter{}

	if _, err := newKeyHandler(acc).GetWebPushKey(context.Background(), &impb.GetWebPushKeyRequest{}); err == nil {
		t.Fatal("expected error without headers")
	}

	if acc.headers != nil {
		t.Fatal("service must not be called without headers")
	}
}

// AC-S9-3: service NotFound is returned unchanged by the handler.
func TestGetWebPushKey_HandlerPassesNotFound(t *testing.T) {
	acc := &keyAccounter{err: status.Error(codes.NotFound, "NO_WEB_PUSH_KEY")}
	ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs("x-webitel-access", "tok"))

	_, err := newKeyHandler(acc).GetWebPushKey(ctx, &impb.GetWebPushKeyRequest{})
	if status.Code(err) != codes.NotFound || status.Convert(err).Message() != "NO_WEB_PUSH_KEY" {
		t.Fatalf("err = %v, want NotFound NO_WEB_PUSH_KEY", err)
	}
}
