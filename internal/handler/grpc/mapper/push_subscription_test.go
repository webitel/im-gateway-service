package mapper_test

import (
	"testing"

	pb "github.com/webitel/im-gateway-service/gen/go/gateway/v1"
	"github.com/webitel/im-gateway-service/internal/handler/grpc/mapper"
)

func TestParsePUSHSubscription(t *testing.T) {
	tests := []struct {
		name     string
		in       *pb.PUSHSubscription
		provider string
		token    string
	}{
		{"fcm", &pb.PUSHSubscription{Token: &pb.PUSHSubscription_Fcm{Fcm: "f"}}, "fcm", "f"},
		{"apn", &pb.PUSHSubscription{Token: &pb.PUSHSubscription_Apn{Apn: "a"}}, "apns", "a"},
		{"web", &pb.PUSHSubscription{Token: &pb.PUSHSubscription_Web{Web: &pb.WebPushSubscription{Endpoint: "e"}}}, "web", "e"},
		{"web proxy", &pb.PUSHSubscription{Token: &pb.PUSHSubscription_WebProxyToken{WebProxyToken: "tok"}}, "web_proxy", "tok"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := mapper.ParsePUSHSubscription(tc.in)
			if got.Provider != tc.provider || got.Token != tc.token {
				t.Fatalf("got %q/%q, want %q/%q", got.Provider, got.Token, tc.provider, tc.token)
			}
		})
	}
}
