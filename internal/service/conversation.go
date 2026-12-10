package service

import (
	"context"

	"google.golang.org/grpc"

	gtw "github.com/webitel/im-gateway-service/gen/go/gateway/v1"
	threadv1 "github.com/webitel/im-gateway-service/gen/go/thread/v1"
	"github.com/webitel/im-gateway-service/infra/auth"
)

type ConversationLister interface {
	ListConversations(ctx context.Context, req *gtw.ListConversationsRequest) (*gtw.ListConversationsResponse, error)
}

type conversationClient interface {
	ListConversations(ctx context.Context, in *threadv1.ListConversationsRequest, opts ...grpc.CallOption) (*threadv1.ListConversationsResponse, error)
}

type ConversationService struct {
	client conversationClient
}

func NewConversationService(client conversationClient) *ConversationService {
	return &ConversationService{client: client}
}

func (s *ConversationService) ListConversations(ctx context.Context, req *gtw.ListConversationsRequest) (*gtw.ListConversationsResponse, error) {
	identity, ok := auth.GetIdentityFromContext(ctx)
	if !ok {
		return nil, auth.IdentityNotFoundErr
	}

	resp, err := s.client.ListConversations(ctx, &threadv1.ListConversationsRequest{
		ThreadId:   req.GetThreadId(),
		DomainId:   int32(identity.GetDomainID()),
		CallerId:   identity.GetContactID(),
		SystemCall: auth.HasPermission(ctx, auth.PermissionIMReadAll),
		Page:       req.GetPage(),
		Size:       req.GetSize(),
	})
	if err != nil {
		return nil, err
	}

	items := make([]*gtw.Conversation, 0, len(resp.GetItems()))
	for _, c := range resp.GetItems() {
		items = append(items, toGatewayConversation(c))
	}

	return &gtw.ListConversationsResponse{
		Items: items,
		Next:  resp.GetNext(),
	}, nil
}

func toGatewayConversation(c *threadv1.Conversation) *gtw.Conversation {
	return &gtw.Conversation{
		Id:          c.GetId(),
		ThreadId:    c.GetThreadId(),
		CreatedAt:   c.GetCreatedAt(),
		ClosedAt:    c.GetClosedAt(),
		CloseReason: gtw.ConversationCloseReason(c.GetCloseReason()),
	}
}
