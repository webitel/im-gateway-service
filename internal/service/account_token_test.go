package service

import (
	"context"
	"io"
	"log/slog"
	"net"
	"slices"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"

	"github.com/webitel/webitel-go-kit/infra/discovery"

	authv1 "github.com/webitel/im-gateway-service/gen/go/auth/v1"
	imauth "github.com/webitel/im-gateway-service/infra/client/im-auth"
	"github.com/webitel/im-gateway-service/internal/service/dto"
)

// fakeAccountServer stubs the im-account-service Account API; only Token is used.
type fakeAccountServer struct {
	authv1.UnimplementedAccountServer

	header chan metadata.MD
}

func (f *fakeAccountServer) Token(ctx context.Context, _ *authv1.TokenRequest) (*authv1.Authorization, error) {
	md, _ := metadata.FromIncomingContext(ctx)
	f.header <- md

	return &authv1.Authorization{}, nil
}

// staticDiscovery resolves every service to a single address.
type staticDiscovery struct {
	discovery.DiscoveryProvider

	addr string
}

func (d staticDiscovery) instances() []*discovery.ServiceInstance {
	return []*discovery.ServiceInstance{{Id: "1", Name: imauth.ServiceName, Endpoints: []string{"grpc://" + d.addr}}}
}

func (d staticDiscovery) GetService(context.Context, string) ([]*discovery.ServiceInstance, error) {
	return d.instances(), nil
}

func (d staticDiscovery) GetWatcher(context.Context, string) (discovery.Watcher, error) {
	updates := make(chan []*discovery.ServiceInstance, 1)
	updates <- d.instances()

	return staticWatcher(updates), nil
}

type staticWatcher chan []*discovery.ServiceInstance

func (w staticWatcher) Next() ([]*discovery.ServiceInstance, error) {
	instances, ok := <-w
	if !ok {
		return nil, context.Canceled
	}

	return instances, nil
}

func (w staticWatcher) Stop() error {
	close(w)

	return nil
}

func TestToken_DropsJWTPayloadHeader(t *testing.T) {
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}

	account := &fakeAccountServer{header: make(chan metadata.MD, 1)}
	srv := grpc.NewServer()
	authv1.RegisterAccountServer(srv, account)

	go func() { _ = srv.Serve(lis) }()

	t.Cleanup(srv.Stop)

	client, err := imauth.New(slog.New(slog.NewTextHandler(io.Discard, nil)), staticDiscovery{addr: lis.Addr().String()}, nil)
	if err != nil {
		t.Fatalf("im-auth client: %v", err)
	}

	t.Cleanup(func() { _ = client.Close() })

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	_, err = NewAccountService(client, nil).Token(ctx, &dto.TokenRequest{Headers: metadata.Pairs(
		xJwtPayloadHeader, "from-request",
		"x-webitel-client", "app-1",
	)})
	if err != nil {
		t.Fatalf("Token: %v", err)
	}

	header := <-account.header

	if got := header.Get(xJwtPayloadHeader); len(got) != 0 {
		t.Errorf("payload = %v, want none", got)
	}

	if got := header.Get("x-webitel-client"); !slices.Equal(got, []string{"app-1"}) {
		t.Errorf("client = %v, want app-1", got)
	}
}
