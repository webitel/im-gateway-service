package imthread

import (
	"context"
	"fmt"
	"log/slog"

	"google.golang.org/grpc"

	"github.com/webitel/webitel-go-kit/infra/discovery"
	rpc "github.com/webitel/webitel-go-kit/infra/transport/gRPC"

	threadv1 "github.com/webitel/im-gateway-service/gen/go/thread/v1"
	webitel "github.com/webitel/im-gateway-service/infra/client"
	infratls "github.com/webitel/im-gateway-service/infra/tls"
)

type ConversationClient struct {
	logger *slog.Logger
	rpc    *rpc.Client[threadv1.ConversationServiceClient]
}

func NewConversationClient(logger *slog.Logger, discovery discovery.DiscoveryProvider, tls *infratls.Config) (*ConversationClient, error) {
	factory := func(conn *grpc.ClientConn) threadv1.ConversationServiceClient {
		return threadv1.NewConversationServiceClient(conn)
	}

	c, err := webitel.New(logger, discovery, ServiceName, tls, factory)
	if err != nil {
		return nil, fmt.Errorf("[im-conversation-client] initialization failed: %w", err)
	}

	return &ConversationClient{
		logger: logger,
		rpc:    c,
	}, nil
}

func (c *ConversationClient) ListConversations(ctx context.Context, in *threadv1.ListConversationsRequest, opts ...grpc.CallOption) (*threadv1.ListConversationsResponse, error) {
	var resp *threadv1.ListConversationsResponse

	err := c.rpc.Execute(ctx, func(api threadv1.ConversationServiceClient) error {
		var err error

		resp, err = api.ListConversations(ctx, in, opts...)

		return err
	})

	return resp, err
}
