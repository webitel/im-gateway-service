package service

import (
	"context"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/protobuf/proto"

	gtw "github.com/webitel/im-gateway-service/gen/go/gateway/v1"
	threadv1 "github.com/webitel/im-gateway-service/gen/go/thread/v1"
	"github.com/webitel/im-gateway-service/infra/auth"
)

type permIdentity struct {
	stubIdentity

	perms []string
}

func (p permIdentity) HasPermission(id string) bool {
	for _, perm := range p.perms {
		if perm == id {
			return true
		}
	}

	return false
}

type fakeConversationClient struct {
	got  *threadv1.ListConversationsRequest
	resp *threadv1.ListConversationsResponse
	err  error
}

func (f *fakeConversationClient) ListConversations(_ context.Context, in *threadv1.ListConversationsRequest, _ ...grpc.CallOption) (*threadv1.ListConversationsResponse, error) {
	f.got = in

	return f.resp, f.err
}

func TestConversationService_ListConversations(t *testing.T) {
	t.Parallel()

	const (
		threadID  = "0193a7c2-5b1e-7d40-9f3a-1c2e4b6d8f01"
		contactID = "11111111-1111-4111-8111-111111111111"
	)

	tests := []struct {
		name           string
		perms          []string
		wantSystemCall bool
	}{
		{name: "member reads as itself"},
		{name: "im_read_all reads as a system call", perms: []string{auth.PermissionIMReadAll}, wantSystemCall: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client := &fakeConversationClient{resp: &threadv1.ListConversationsResponse{
				Items: []*threadv1.Conversation{
					{Id: "c2", ThreadId: threadID, DomainId: 7, CreatedAt: 2000},
					{Id: "c1", ThreadId: threadID, DomainId: 7, CreatedAt: 1000, ClosedAt: 1500, CloseReason: threadv1.ConversationCloseReason_CONVERSATION_CLOSE_REASON_AGENT_LEAVE},
				},
				Next: true,
			}}

			ctx := context.WithValue(context.Background(), auth.AuthContextKey, auth.Identifier(permIdentity{
				stubIdentity: stubIdentity{contactID: contactID, domainID: 7},
				perms:        tt.perms,
			}))

			got, err := NewConversationService(client).ListConversations(ctx, &gtw.ListConversationsRequest{ThreadId: threadID, Page: 2, Size: 5})
			if err != nil {
				t.Fatalf("ListConversations: %v", err)
			}

			wantReq := &threadv1.ListConversationsRequest{
				ThreadId:   threadID,
				DomainId:   7,
				CallerId:   contactID,
				SystemCall: tt.wantSystemCall,
				Page:       2,
				Size:       5,
			}
			if !proto.Equal(client.got, wantReq) {
				t.Fatalf("request to im-thread = %v, want %v", client.got, wantReq)
			}

			want := &gtw.ListConversationsResponse{
				Items: []*gtw.Conversation{
					{Id: "c2", ThreadId: threadID, CreatedAt: 2000},
					{Id: "c1", ThreadId: threadID, CreatedAt: 1000, ClosedAt: 1500, CloseReason: gtw.ConversationCloseReason_CONVERSATION_CLOSE_REASON_AGENT_LEAVE},
				},
				Next: true,
			}
			if !proto.Equal(got, want) {
				t.Fatalf("response = %v, want %v", got, want)
			}
		})
	}
}

func TestConversationService_ListConversations_NoIdentity(t *testing.T) {
	t.Parallel()

	client := &fakeConversationClient{}

	_, err := NewConversationService(client).ListConversations(context.Background(), &gtw.ListConversationsRequest{})
	if err == nil {
		t.Fatal("expected an error without identity")
	}

	if client.got != nil {
		t.Fatal("im-thread must not be called without identity")
	}
}

func TestConversationCloseReason_MatchesThreadEnum(t *testing.T) {
	t.Parallel()

	for v, name := range threadv1.ConversationCloseReason_name {
		if got := gtw.ConversationCloseReason(v).String(); got != name {
			t.Errorf("gateway enum %d = %s, im-thread = %s", v, got, name)
		}
	}

	if len(gtw.ConversationCloseReason_name) != len(threadv1.ConversationCloseReason_name) {
		t.Errorf("gateway has %d reasons, im-thread has %d", len(gtw.ConversationCloseReason_name), len(threadv1.ConversationCloseReason_name))
	}
}
