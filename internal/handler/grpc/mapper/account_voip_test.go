package mapper_test

import (
	"testing"

	"google.golang.org/protobuf/proto"

	authv1 "github.com/webitel/im-gateway-service/gen/go/auth/v1"
	pb "github.com/webitel/im-gateway-service/gen/go/gateway/v1"
	authmap "github.com/webitel/im-gateway-service/infra/client/im-auth/mapper/generated"
	"github.com/webitel/im-gateway-service/internal/handler/grpc/mapper/generated"
)

// TestAuthorization_VoipAccount verifies that the im-auth Authorization.voip
// (SIP account) passes through the gateway (auth → dto → gateway) losslessly.
func TestAuthorization_VoipAccount(t *testing.T) {
	voip := &authv1.VoipAccount{
		Proxy:       []string{"sip:proxy.example.com;transport=tls"},
		Realm:       "example.com",
		UserId:      "AAECAwQFBgcICQoLDA0ODw",
		AuthId:      "device-1",
		Secret:      "secret",
		Video:       true,
		WsUri:       "wss://sip.example.com/ws",
		DisplayName: "Alice",
		Registrar:   "sip:example.com",
		Expires:     600,
		IceServers: []*authv1.IceServer{
			{Urls: []string{"stun:stun.example.com:3478"}},
			{
				Urls:       []string{"turn:turn.example.com:3478?transport=udp"},
				Username:   "1700000000:AAECAwQFBgcICQoLDA0ODw",
				Credential: "hmac",
				ExpiresAt:  1700000000000,
			},
		},
		Media: &authv1.VoipMedia{
			Srtp:   authv1.SRTPMode_SRTP_MODE_MANDATORY,
			Keying: []authv1.SRTPKeying{authv1.SRTPKeying_SRTP_KEYING_DTLS, authv1.SRTPKeying_SRTP_KEYING_SDES},
			Codecs: []string{"opus", "PCMA"},
		},
	}

	authN, err := (&authmap.InMapperImpl{}).ToAuthorization(&authv1.Authorization{
		Id:   "session-1",
		Voip: voip,
	})
	if err != nil {
		t.Fatalf("auth → dto: %v", err)
	}

	got, err := (&generated.AccountToPbMapperImpl{}).ToAuthorization(authN)
	if err != nil {
		t.Fatalf("dto → gateway: %v", err)
	}

	// Both VoipAccount messages share the same wire format.
	data, err := proto.Marshal(voip)
	if err != nil {
		t.Fatal(err)
	}

	want := &pb.VoipAccount{}
	if err = proto.Unmarshal(data, want); err != nil {
		t.Fatal(err)
	}

	if !proto.Equal(got.GetVoip(), want) {
		t.Fatalf("voip = %v, want %v", got.GetVoip(), want)
	}

	// No SIP account ; no voip
	authN, _ = (&authmap.InMapperImpl{}).ToAuthorization(&authv1.Authorization{Id: "session-2"})
	if got, _ = (&generated.AccountToPbMapperImpl{}).ToAuthorization(authN); got.GetVoip() != nil {
		t.Fatalf("voip = %v, want nil", got.GetVoip())
	}
}

// TestRegisterDevice_Voip verifies that both [push] and [voip] subscriptions
// pass through the gateway (gateway → dto → auth) within the same request.
func TestRegisterDevice_Voip(t *testing.T) {
	in := &pb.RegisterDeviceRequest{
		Push: &pb.PUSHSubscription{Token: &pb.PUSHSubscription_Fcm{Fcm: "fcm-token"}},
		Voip: &pb.PUSHSubscription{Token: &pb.PUSHSubscription_Apn{Apn: "voip-token"}},
	}

	req := (&authmap.OutMapperImpl{}).ToRegisterDeviceRequest(
		(&generated.AccountToDtoMapperImpl{}).ToRegisterDeviceRequest(in),
	)
	if req.GetPush().GetFcm() != "fcm-token" || req.GetVoip().GetApn() != "voip-token" {
		t.Fatalf("register = %v, want push.fcm and voip.apn", req)
	}

	unreg := (&authmap.OutMapperImpl{}).ToUnregisterDeviceRequest(
		(&generated.AccountToDtoMapperImpl{}).ToUnregisterDeviceRequest(&pb.UnregisterDeviceRequest{
			Voip: in.GetVoip(),
		}),
	)
	if unreg.GetPush() != nil || unreg.GetVoip().GetApn() != "voip-token" {
		t.Fatalf("unregister = %v, want voip.apn only", unreg)
	}
}
