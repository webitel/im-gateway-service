package client

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/keepalive"

	ds "github.com/webitel/webitel-go-kit/infra/discovery"
	"github.com/webitel/webitel-go-kit/infra/transport/grpcclient"

	infratls "github.com/webitel/im-gateway-service/infra/tls"
)

const callTimeout = time.Minute

type Client[T any] struct {
	conn *grpc.ClientConn
	api  T
}

// New dials a service found through discovery. A nil tlsConf means plaintext.
func New[T any](_ *slog.Logger, dp ds.DiscoveryProvider, target string, tlsConf *infratls.Config, factory func(*grpc.ClientConn) T) (*Client[T], error) {
	cfg := grpcclient.Config{Timeout: callTimeout}
	if tlsConf != nil {
		cfg.TLS = tlsConf.Client
	}

	conn, err := grpcclient.Dial(fmt.Sprintf("discovery:///%s", target), cfg,
		grpcclient.WithDiscovery(dp),
		grpcclient.WithRetry(grpcclient.RetryPolicy{MaxAttempts: 1}),
		grpcclient.WithKeepalive(keepalive.ClientParameters{
			Time:                10 * time.Minute,
			Timeout:             20 * time.Second,
			PermitWithoutStream: false,
		}),
	)
	if err != nil {
		return nil, err
	}

	return &Client[T]{conn: conn, api: factory(conn)}, nil
}

func (c *Client[T]) Execute(_ context.Context, fn func(T) error) error {
	return fn(c.api)
}

func (c *Client[T]) API() T {
	return c.api
}

func (c *Client[T]) Close() error {
	return c.conn.Close()
}
