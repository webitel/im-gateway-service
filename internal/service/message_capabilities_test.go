package service

import (
	"context"
	"errors"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/webitel/im-gateway-service/gen/go/contact/v1"
	gtwthread "github.com/webitel/im-gateway-service/gen/go/gateway/v1"
	providerv1 "github.com/webitel/im-gateway-service/gen/go/provider/v1"
	threadv1 "github.com/webitel/im-gateway-service/gen/go/thread/v1"
	"github.com/webitel/im-gateway-service/internal/service/dto"
)

func TestThreadChannelService_AttachCapabilities(t *testing.T) {
	native := &gtwthread.MessageCapabilities{Reply: true, Edit: true, Delete: true}
	replyOnly := &gtwthread.MessageCapabilities{Reply: true}
	none := &gtwthread.MessageCapabilities{}

	contacts := map[string]*contact.Contact{
		"operator": {Id: "operator", IssId: WebitelIssuer},
		"bot":      {Id: "bot", IssId: "bot", IsBot: true},
		"client":   {Id: "client", IssId: "https://client.example", AppId: "app-1"},
	}

	gates := func(in *providerv1.GetGateRequest) (*providerv1.GetGateResponse, error) {
		switch in.GetId() {
		case "gate-reply":
			return &providerv1.GetGateResponse{Item: &providerv1.ProviderSummary{
				Id: in.GetId(), Capabilities: &providerv1.ProviderStatusCapabilities{Reply: true},
			}}, nil
		case "gate-undeclared":
			return &providerv1.GetGateResponse{Item: &providerv1.ProviderSummary{Id: in.GetId()}}, nil
		default:
			return nil, errors.New("connection refused")
		}
	}

	tests := []struct {
		name   string
		source *threadv1.ThreadSource
		member *threadv1.ThreadMember
		want   *gtwthread.MessageCapabilities
	}{
		{name: "gate that supports replies", member: &threadv1.ThreadMember{ContactId: "client", Via: "gate-reply"}, want: replyOnly},
		{name: "gate that declares nothing", member: &threadv1.ThreadMember{ContactId: "client", Via: "gate-undeclared"}, want: none},
		{name: "gate lookup failure leaves it unset", member: &threadv1.ThreadMember{ContactId: "client", Via: "gate-down"}},
		{name: "application client without a gate", member: &threadv1.ThreadMember{ContactId: "client"}, want: native},
		{
			name:   "client without own gate uses the thread gate",
			source: &threadv1.ThreadSource{Id: "gate-reply"},
			member: &threadv1.ThreadMember{ContactId: "client"},
			want:   replyOnly,
		},
		{name: "operator row carrying the gate stays native", member: &threadv1.ThreadMember{ContactId: "operator", Via: "gate-undeclared"}, want: native},
		{name: "bot row carrying the gate stays native", member: &threadv1.ThreadMember{ContactId: "bot", IsBot: true, Via: "gate-undeclared"}, want: native},
		{name: "unknown contact", member: &threadv1.ThreadMember{ContactId: "missing"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := NewThreadChannelService(&fakeGates{fn: gates}, &fakeApps{}, discardLogger())
			tt.member.Id = "member-1"
			thr := &threadv1.Thread{Source: tt.source, Members: []*threadv1.ThreadMember{tt.member}}
			dst := convertToThread("", thr, contacts)

			svc.AttachCapabilities(context.Background(), 7, thr, contacts, dst)

			if got := dst.GetMembers()[0].GetContact().GetCapabilities(); !proto.Equal(got, tt.want) {
				t.Errorf("capabilities = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestThreadChannelService_ChannelAndCapabilitiesShareLookup(t *testing.T) {
	gates := &fakeGates{fn: func(*providerv1.GetGateRequest) (*providerv1.GetGateResponse, error) {
		return &providerv1.GetGateResponse{Item: &providerv1.ProviderSummary{Id: "gate-1"}}, nil
	}}
	th := &thread{channels: NewThreadChannelService(gates, &fakeApps{}, discardLogger())}
	thr := &threadv1.Thread{Members: []*threadv1.ThreadMember{{Id: "m", ContactId: "c", Via: "gate-1"}}}
	contacts := map[string]*contact.Contact{"c": {Id: "c", IssId: "whatsapp"}}

	got := th.withChannel(context.Background(), readCallerIdentity{}, thr, contacts)

	if got.GetChannel() == nil || got.GetMembers()[0].GetContact().GetCapabilities() == nil {
		t.Errorf("withChannel() channel = %v, member = %v, want both resolved", got.GetChannel(), got.GetMembers()[0])
	}

	if gates.calls.Load() != 1 {
		t.Errorf("GetGate calls = %d, want 1", gates.calls.Load())
	}
}

func TestUpdatesEnrich_DialogCapabilities(t *testing.T) {
	gates := &fakeGates{fn: func(*providerv1.GetGateRequest) (*providerv1.GetGateResponse, error) {
		return &providerv1.GetGateResponse{Item: &providerv1.ProviderSummary{
			Id: "gate-1", Capabilities: &providerv1.ProviderStatusCapabilities{Reply: true},
		}}, nil
	}}
	s := &updates{
		contacts: &fakeContacts{list: []*contact.Contact{{Id: "client", IssId: "whatsapp"}}},
		channels: NewThreadChannelService(gates, &fakeApps{}, discardLogger()),
	}
	upd := &dto.ThreadUpdates{RawDialog: &threadv1.Thread{
		Id: "t1", Members: []*threadv1.ThreadMember{{Id: "m", ContactId: "client", Via: "gate-1"}},
	}}

	if err := s.enrich(context.Background(), "", 7, []*dto.ThreadUpdates{upd}); err != nil {
		t.Fatal(err)
	}

	if got := upd.Dialog.GetMembers()[0].GetContact().GetCapabilities(); !got.GetReply() || got.GetEdit() || got.GetDelete() {
		t.Errorf("dialog member capabilities = %v, want only reply", got)
	}
}
