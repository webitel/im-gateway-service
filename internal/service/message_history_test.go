package service

import (
	"reflect"
	"slices"
	"testing"

	contactv1 "github.com/webitel/im-gateway-service/gen/go/contact/v1"
	threadv1 "github.com/webitel/im-gateway-service/gen/go/thread/v1"
	"github.com/webitel/im-gateway-service/internal/service/dto"
)

func Test_newMessageSender(t *testing.T) {
	operator := &contactv1.Contact{
		Id:              "op",
		Name:            "Real Name",
		ChatDisplayName: "Support",
		Subject:         "op",
		IssId:           WebitelIssuer,
		Username:        "operator",
	}
	member := &threadv1.ThreadMember{
		Id:        "member1",
		ContactId: "op",
		Role:      threadv1.ThreadRole_ROLE_OWNER,
	}

	tests := []struct {
		name      string
		readerIss string
		contact   *contactv1.Contact
		member    *threadv1.ThreadMember
		want      *dto.MessageSender
	}{
		{
			name:      "external reader sees operator chat display name",
			readerIss: "portal",
			contact:   operator,
			member:    member,
			want: &dto.MessageSender{
				Sub:      "op",
				Iss:      WebitelIssuer,
				Type:     "",
				Name:     "Support",
				MemberID: "member1",
				Role:     int(threadv1.ThreadRole_ROLE_OWNER),
				Username: "operator",
			},
		},
		{
			name:      "webitel reader sees operator real name",
			readerIss: WebitelIssuer,
			contact:   operator,
			member:    member,
			want: &dto.MessageSender{
				Sub:      "op",
				Iss:      WebitelIssuer,
				Type:     "",
				Name:     "Real Name",
				MemberID: "member1",
				Role:     int(threadv1.ThreadRole_ROLE_OWNER),
				Username: "operator",
			},
		},
		{
			name:      "reactor without thread membership keeps empty member fields",
			readerIss: "portal",
			contact:   operator,
			member:    nil,
			want: &dto.MessageSender{
				Sub:      "op",
				Iss:      WebitelIssuer,
				Type:     "",
				Name:     "Support",
				MemberID: "",
				Role:     0,
				Username: "operator",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := newMessageSender(tt.readerIss, tt.contact, tt.member)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("newMessageSender() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func Test_participantFields_requestChatDisplayName(t *testing.T) {
	if !slices.Contains(participantFields, "chat_display_name") {
		t.Errorf("participantFields = %v, want it to contain %q", participantFields, "chat_display_name")
	}
}
