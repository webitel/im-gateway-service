package server

import (
	"go.uber.org/fx"

	"github.com/webitel/webitel-go-kit/infra/health"
	"github.com/webitel/webitel-go-kit/infra/transport/grpcserver"
	"github.com/webitel/webitel-go-kit/pkg/logging"

	"github.com/webitel/im-gateway-service/config"
	gatewayv1 "github.com/webitel/im-gateway-service/gen/go/gateway/v1"
	"github.com/webitel/im-gateway-service/infra/auth"
	infratls "github.com/webitel/im-gateway-service/infra/tls"
)

var Module = fx.Module("grpc_server",
	fx.Provide(ProvideServer),
)

func ProvideServer(
	cfg *config.Config,
	log *logging.Logger,
	tlsConf *infratls.Config,
	auther auth.Authorizer,
	h *health.Registry,
	lc fx.Lifecycle,
) (*grpcserver.Server, error) {
	srv, err := grpcserver.New(
		grpcserver.Config{Addr: cfg.Service.Addr, TLS: tlsConf.Server},
		serverOptions(log, auther, h)...,
	)
	if err != nil {
		return nil, err
	}

	lc.Append(fx.Hook{OnStart: srv.Start, OnStop: srv.Stop})

	return srv, nil
}

func serverOptions(log *logging.Logger, auther auth.Authorizer, h *health.Registry) []grpcserver.Option {
	return []grpcserver.Option{
		grpcserver.WithLogger(log),
		grpcserver.WithHealth(h),
		grpcserver.WithAuth(auther.SetIdentity),
		grpcserver.WithPublicMethods(gatewayv1.Account_Token_FullMethodName),
	}
}
