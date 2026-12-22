package standard

import (
	"context"
	"slices"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"

	"github.com/webitel/im-gateway-service/internal/service/dto"
)

// fakeInspector records the metadata it was called with and answers with the given response header.
type fakeInspector struct {
	header metadata.MD
	got    metadata.MD
}

func (f *fakeInspector) Inspect(ctx context.Context, opts ...grpc.CallOption) (*dto.Authorization, error) {
	f.got, _ = metadata.FromOutgoingContext(ctx)

	for _, opt := range opts {
		if h, ok := opt.(grpc.HeaderCallOption); ok {
			*h.HeaderAddr = f.header
		}
	}

	return &dto.Authorization{Dc: 1, Contact: &dto.AuthContact{Id: "contact-1"}}, nil
}

func TestResolveUserIdentity_JWTPayloadOnlyFromResponse(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		header metadata.MD
		want   []string
	}{
		{name: "response without payload"},
		{name: "response with payload", header: metadata.Pairs(XJwtPayloadHeader, "from-response"), want: []string{"from-response"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			auther := &fakeInspector{header: tt.header}
			ctx := metadata.NewIncomingContext(t.Context(), metadata.Pairs(
				XJwtPayloadHeader, "from-request",
				"x-webitel-access", "token",
			))

			ctx, _, err := (&Authorizer{auther: auther}).resolveUserIdentity(ctx)
			if err != nil {
				t.Fatalf("resolveUserIdentity: %v", err)
			}

			if got := auther.got.Get(XJwtPayloadHeader); len(got) != 0 {
				t.Errorf("Inspect payload = %v, want none", got)
			}

			if got := auther.got.Get("x-webitel-access"); !slices.Equal(got, []string{"token"}) {
				t.Errorf("Inspect access = %v, want the request token", got)
			}

			incoming, _ := metadata.FromIncomingContext(ctx)
			if got := incoming.Get(XJwtPayloadHeader); !slices.Equal(got, tt.want) {
				t.Errorf("incoming payload = %v, want %v", got, tt.want)
			}

			outgoing, _ := metadata.FromOutgoingContext(ctx)
			if got := outgoing.Get(XJwtPayloadHeader); !slices.Equal(got, tt.want) {
				t.Errorf("outgoing payload = %v, want %v", got, tt.want)
			}
		})
	}
}
