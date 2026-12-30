package server

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"testing"
	"time"

	"go.uber.org/fx"

	healthfx "github.com/webitel/webitel-go-kit/infra/health/fx"
	"github.com/webitel/webitel-go-kit/infra/transport/grpcserver"
	"github.com/webitel/webitel-go-kit/pkg/logging"

	"github.com/webitel/im-gateway-service/config"
	"github.com/webitel/im-gateway-service/infra/auth"
	grpcsrv "github.com/webitel/im-gateway-service/infra/server/grpc"
	httpsrv "github.com/webitel/im-gateway-service/infra/server/http"
	"github.com/webitel/im-gateway-service/infra/tls"
)

type anyIdentity struct{}

func (anyIdentity) SetIdentity(ctx context.Context) (context.Context, error) { return ctx, nil }

func TestHealth_Lifecycle(t *testing.T) {
	cfg := &config.Config{}
	cfg.Service.Addr = freeAddr(t)
	cfg.Service.HTTP.Addr = freeAddr(t)

	app := fx.New(
		fx.NopLogger,
		fx.Supply(cfg, logging.Bootstrap(), slog.New(slog.NewTextHandler(io.Discard, nil))),
		fx.Provide(
			http.NewServeMux,
			func(mux *http.ServeMux) http.Handler { return mux },
			func() auth.Authorizer { return anyIdentity{} },
		),
		healthfx.Module(healthfx.Config{}),
		httpsrv.Module,
		tls.Module,
		grpcsrv.Module,
		fx.Invoke(func(*grpcserver.Server) {}),
		fx.Invoke(registerHealth),
		healthfx.Shutdown(),
	)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := app.Start(ctx); err != nil {
		t.Fatalf("start app: %v", err)
	}

	waitReadyz(t, "http://"+cfg.Service.HTTP.Addr+"/readyz")

	if err := app.Stop(context.Background()); err != nil {
		t.Fatalf("stop app: %v", err)
	}
}

func waitReadyz(t *testing.T, url string) {
	t.Helper()

	deadline := time.Now().Add(10 * time.Second)

	for {
		resp, err := http.Get(url)
		if err == nil {
			if cerr := resp.Body.Close(); cerr != nil {
				t.Errorf("close body: %v", cerr)
			}

			if resp.StatusCode == http.StatusOK {
				return
			}
		}

		if time.Now().After(deadline) {
			t.Fatalf("GET %s never returned 200: last err %v", url, err)
		}

		time.Sleep(50 * time.Millisecond)
	}
}

func freeAddr(t *testing.T) string {
	t.Helper()

	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("pick free port: %v", err)
	}

	addr := l.Addr().String()

	if err := l.Close(); err != nil {
		t.Fatalf("release free port: %v", err)
	}

	return addr
}
