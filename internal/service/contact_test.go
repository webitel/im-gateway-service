package service

import (
	"slices"
	"testing"

	contactv1 "github.com/webitel/im-gateway-service/gen/go/contact/v1"
)

func Test_applyDisplayName(t *testing.T) {
	tests := []struct {
		name      string
		readerIss string
		contact   *contactv1.Contact
		want      string
	}{
		{name: "external reader sees operator chat name", readerIss: "portal", contact: &contactv1.Contact{Name: "Real Name", IssId: WebitelIssuer, ChatDisplayName: "Support"}, want: "Support"},
		{name: "webitel reader sees operator real name", readerIss: WebitelIssuer, contact: &contactv1.Contact{Name: "Real Name", IssId: WebitelIssuer, ChatDisplayName: "Support"}, want: "Real Name"},
		{name: "system call sees operator real name", readerIss: "", contact: &contactv1.Contact{Name: "Real Name", IssId: WebitelIssuer, ChatDisplayName: "Support"}, want: "Real Name"},
		{name: "operator without chat name keeps real name", readerIss: "portal", contact: &contactv1.Contact{Name: "Real Name", IssId: WebitelIssuer}, want: "Real Name"},
		{name: "non-operator is never substituted", readerIss: "portal", contact: &contactv1.Contact{Name: "Real Name", IssId: "portal", ChatDisplayName: "Support"}, want: "Real Name"},
		{name: "empty name stays empty", readerIss: "portal", contact: &contactv1.Contact{Username: "agent", IssId: "portal"}, want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			applyDisplayName(tt.readerIss, tt.contact)

			if tt.contact.GetName() != tt.want {
				t.Errorf("name = %q, want %q", tt.contact.GetName(), tt.want)
			}
		})
	}

	applyDisplayName("portal", nil) // must not panic
}

func Test_withDisplayNameFields(t *testing.T) {
	tests := []struct {
		name   string
		fields []string
		want   []string
	}{
		{name: "empty mask uses defaults", fields: nil, want: nil},
		{name: "mask without name is untouched", fields: []string{"id", "username"}, want: []string{"id", "username"}},
		{name: "name adds issuer and chat name", fields: []string{"id", "name"}, want: []string{"id", "name", "issuer_id", "chat_display_name"}},
		{name: "already complete mask is untouched", fields: []string{"name", "chat_display_name", "issuer_id"}, want: []string{"name", "chat_display_name", "issuer_id"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := withDisplayNameFields(tt.fields); !slices.Equal(got, tt.want) {
				t.Errorf("withDisplayNameFields() = %v, want %v", got, tt.want)
			}
		})
	}
}
