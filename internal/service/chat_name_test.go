package service

import (
	"slices"
	"testing"

	contactv1 "github.com/webitel/im-gateway-service/gen/go/contact/v1"
	threadv1 "github.com/webitel/im-gateway-service/gen/go/thread/v1"
)

// chatNameOperator returns a contact owned by the "webitel" issuer, i.e. an operator.
func chatNameOperator(chatDisplayName string) *contactv1.Contact {
	return &contactv1.Contact{
		Id:              "op",
		Name:            "Real Name",
		ChatDisplayName: chatDisplayName,
		Subject:         "op",
		IssId:           WebitelIssuer,
		Username:        "operator",
	}
}

func chatNameCustomer() *contactv1.Contact {
	return &contactv1.Contact{
		Id:              "cust",
		Name:            "Customer",
		ChatDisplayName: "Ignored",
		Subject:         "cust",
		IssId:           "portal",
		Username:        "customer",
	}
}

var chatNameCases = []struct {
	name      string
	readerIss string
	contact   *contactv1.Contact
	want      string
}{
	{"external reader sees operator chat display name", "portal", chatNameOperator("Support"), "Support"},
	{"webitel reader sees operator real name", WebitelIssuer, chatNameOperator("Support"), "Real Name"},
	{"system reader with empty issuer sees operator real name", "", chatNameOperator("Support"), "Real Name"},
	{"external reader falls back to real name when chat name is empty", "portal", chatNameOperator(""), "Real Name"},
	{"external reader never sees chat name of a non-operator", "portal", chatNameCustomer(), "Customer"},
}

func Test_senderMap_chatName(t *testing.T) {
	for _, tt := range chatNameCases {
		t.Run(tt.name, func(t *testing.T) {
			member := &threadv1.ThreadMember{Id: "m1", ContactId: tt.contact.GetId(), Role: threadv1.ThreadRole_ROLE_OWNER}
			got := senderMap(tt.readerIss, []*contactv1.Contact{tt.contact}, []*threadv1.ThreadMember{member})[tt.contact.GetId()]

			if got.Name != tt.want {
				t.Errorf("senderMap().Name = %q, want %q", got.Name, tt.want)
			}

			if got.MemberID != "m1" || got.Username != tt.contact.GetUsername() {
				t.Errorf("senderMap() lost member/username: %+v", got)
			}
		})
	}
}

func Test_convertToThread_chatName(t *testing.T) {
	for _, tt := range chatNameCases {
		t.Run(tt.name, func(t *testing.T) {
			thr := &threadv1.Thread{
				Id:      "thread1",
				Kind:    threadv1.ThreadKind_DIRECT,
				Members: []*threadv1.ThreadMember{{Id: "m1", ContactId: tt.contact.GetId()}},
			}
			got := convertToThread(tt.readerIss, thr, map[string]*contactv1.Contact{tt.contact.GetId(): tt.contact})

			if name := got.GetMembers()[0].GetContact().GetName(); name != tt.want {
				t.Errorf("convertToThread() member name = %q, want %q", name, tt.want)
			}
		})
	}
}

func Test_convertToContact_chatName(t *testing.T) {
	for _, tt := range chatNameCases {
		t.Run(tt.name, func(t *testing.T) {
			if got := convertToContact(tt.readerIss, tt.contact).GetName(); got != tt.want {
				t.Errorf("convertToContact().Name = %q, want %q", got, tt.want)
			}
		})
	}
}

func Test_contactRealName_ignoresChatName(t *testing.T) {
	if got := contactRealName(chatNameOperator("Support")); got != "Real Name" {
		t.Errorf("contactRealName() = %q, want %q", got, "Real Name")
	}

	if got := contactRealName(&contactv1.Contact{ChatDisplayName: "Support"}); got != NoNameRecipient {
		t.Errorf("contactRealName() = %q, want %q", got, NoNameRecipient)
	}
}

func Test_participantFields_requestChatDisplayName(t *testing.T) {
	if !slices.Contains(participantFields, "chat_display_name") {
		t.Errorf("participantFields = %v, want it to contain %q", participantFields, "chat_display_name")
	}
}
