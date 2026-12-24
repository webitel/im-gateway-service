package mapper_test

import (
	"testing"

	"google.golang.org/protobuf/proto"

	authv1 "github.com/webitel/im-gateway-service/gen/go/auth/v1"
	"github.com/webitel/im-gateway-service/infra/client/im-auth/mapper"
	"github.com/webitel/im-gateway-service/internal/service/dto"
)

func TestToPbPUSHSubscription(t *testing.T) {
	tests := []struct {
		name string
		in   *dto.PUSHSubscription
		want *authv1.PUSHSubscription
	}{
		{"fcm", &dto.PUSHSubscription{Provider: "fcm", Token: "f"}, &authv1.PUSHSubscription{Token: &authv1.PUSHSubscription_Fcm{Fcm: "f"}}},
		{"apns", &dto.PUSHSubscription{Provider: "apns", Token: "a"}, &authv1.PUSHSubscription{Token: &authv1.PUSHSubscription_Apn{Apn: "a"}}},
		{"web", &dto.PUSHSubscription{Provider: "web", Token: "e"}, &authv1.PUSHSubscription{Token: &authv1.PUSHSubscription_Web{Web: &authv1.WebPushSubscription{Endpoint: "e"}}}},
		{"web proxy", &dto.PUSHSubscription{Provider: "web_proxy", Token: "tok"}, &authv1.PUSHSubscription{Token: &authv1.PUSHSubscription_WebProxyToken{WebProxyToken: "tok"}}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := mapper.ToPbPUSHSubscription(tc.in)
			if !proto.Equal(tc.want, got) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}
