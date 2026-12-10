package grpc

import (
	"context"

	"github.com/webitel/webitel-go-kit/pkg/errors"

	impb "github.com/webitel/im-gateway-service/gen/go/gateway/v1"
	"github.com/webitel/im-gateway-service/internal/service"
)

var _ impb.ConversationServiceServer = (*ConversationServer)(nil)

type ConversationServer struct {
	impb.UnimplementedConversationServiceServer

	lister service.ConversationLister
}

func NewConversationServer(lister service.ConversationLister) *ConversationServer {
	return &ConversationServer{lister: lister}
}

func (s *ConversationServer) ListConversations(ctx context.Context, req *impb.ListConversationsRequest) (*impb.ListConversationsResponse, error) {
	if req == nil {
		return nil, errors.InvalidArgument("request cannot be nil")
	}

	return s.lister.ListConversations(ctx, req)
}
