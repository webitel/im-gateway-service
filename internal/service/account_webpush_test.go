package service

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

type fakeKeyAuth struct {
	accountAuthClient

	calls   int
	headers metadata.MD
	key     string
	err     error
}

func (f *fakeKeyAuth) GetWebPushKey(ctx context.Context, _ ...grpc.CallOption) (string, error) {
	f.calls++
	f.headers, _ = metadata.FromOutgoingContext(ctx)

	return f.key, f.err
}

func newKeyService(c *fakeKeyAuth) *AccountService {
	return &AccountService{logger: slog.New(slog.NewTextHandler(io.Discard, nil)), client: c}
}

// AC-S9-1: the caller's credentials are forwarded so account resolves the app.
func TestGetWebPushKey_ReturnsKey(t *testing.T) {
	fake := &fakeKeyAuth{key: "BPublicKey"}
	headers := metadata.Pairs("x-webitel-access", "tok", "x-webitel-client", "app-1")

	res, err := newKeyService(fake).GetWebPushKey(context.Background(), headers)
	if err != nil {
		t.Fatalf("GetWebPushKey: %v", err)
	}

	if res.GetPublicKey() != "BPublicKey" {
		t.Fatalf("public key = %q, want BPublicKey", res.GetPublicKey())
	}

	if got := fake.headers.Get("x-webitel-access"); len(got) != 1 || got[0] != "tok" {
		t.Fatalf("forwarded access = %v, want [tok]", got)
	}

	if got := fake.headers.Get("x-webitel-client"); len(got) != 1 || got[0] != "app-1" {
		t.Fatalf("forwarded client = %v, want [app-1]", got)
	}
}

// AC-S9-2: no headers means no credentials; account is never called.
func TestGetWebPushKey_NoHeaders(t *testing.T) {
	fake := &fakeKeyAuth{key: "BPublicKey"}

	if _, err := newKeyService(fake).GetWebPushKey(context.Background(), nil); err == nil {
		t.Fatal("expected error without headers")
	}

	if fake.calls != 0 {
		t.Fatalf("account called %d times, want 0", fake.calls)
	}
}

// AC-S9-3: account NotFound NO_WEB_PUSH_KEY is passed through unchanged.
func TestGetWebPushKey_PassesNotFound(t *testing.T) {
	want := status.Error(codes.NotFound, "NO_WEB_PUSH_KEY")
	fake := &fakeKeyAuth{err: want}

	_, err := newKeyService(fake).GetWebPushKey(context.Background(), metadata.Pairs("x-webitel-access", "tok"))
	if !errors.Is(err, want) && err != want {
		t.Fatalf("err = %v, want %v", err, want)
	}

	if status.Code(err) != codes.NotFound || status.Convert(err).Message() != "NO_WEB_PUSH_KEY" {
		t.Fatalf("status = %v, want NotFound NO_WEB_PUSH_KEY", err)
	}
}
