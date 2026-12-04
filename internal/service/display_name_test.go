package service

import (
	"testing"

	contactv1 "github.com/webitel/im-gateway-service/gen/go/contact/v1"
)

func Test_displayName(t *testing.T) {
	tests := []struct {
		name       string
		readerIss  string
		contactIss string
		chatName   string
		want       string
	}{
		// webitel reader always sees the real name
		{name: "webitel reader, operator, empty chat name", readerIss: WebitelIssuer, contactIss: WebitelIssuer, chatName: "", want: "Real Name"},
		{name: "webitel reader, operator, chat name set", readerIss: WebitelIssuer, contactIss: WebitelIssuer, chatName: "Support", want: "Real Name"},
		{name: "webitel reader, non-operator, empty chat name", readerIss: WebitelIssuer, contactIss: "portal", chatName: "", want: "Real Name"},
		{name: "webitel reader, non-operator, chat name set", readerIss: WebitelIssuer, contactIss: "portal", chatName: "Support", want: "Real Name"},

		// external reader sees the chat display name only for operators
		{name: "external reader, operator, empty chat name", readerIss: "portal", contactIss: WebitelIssuer, chatName: "", want: "Real Name"},
		{name: "external reader, operator, chat name set", readerIss: "portal", contactIss: WebitelIssuer, chatName: "Support", want: "Support"},
		{name: "external reader, non-operator, empty chat name", readerIss: "portal", contactIss: "portal", chatName: "", want: "Real Name"},
		{name: "external reader, non-operator, chat name set", readerIss: "portal", contactIss: "portal", chatName: "Support", want: "Real Name"},

		// system call with empty issuer always sees the real name
		{name: "empty reader issuer, operator, empty chat name", readerIss: "", contactIss: WebitelIssuer, chatName: "", want: "Real Name"},
		{name: "empty reader issuer, operator, chat name set", readerIss: "", contactIss: WebitelIssuer, chatName: "Support", want: "Real Name"},
		{name: "empty reader issuer, non-operator, empty chat name", readerIss: "", contactIss: "portal", chatName: "", want: "Real Name"},
		{name: "empty reader issuer, non-operator, chat name set", readerIss: "", contactIss: "portal", chatName: "Support", want: "Real Name"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := displayName(tt.readerIss, tt.contactIss, "Real Name", tt.chatName)
			if got != tt.want {
				t.Errorf("displayName() = %q, want %q", got, tt.want)
			}
		})
	}
}

func Test_contactDisplayName(t *testing.T) {
	tests := []struct {
		name      string
		readerIss string
		contact   *contactv1.Contact
		want      string
	}{
		{
			name:      "nil contact",
			readerIss: "portal",
			contact:   nil,
			want:      "",
		},
		{
			name:      "operator seen by external reader uses chat display name",
			readerIss: "portal",
			contact:   &contactv1.Contact{Name: "Real Name", Username: "op", IssId: WebitelIssuer, ChatDisplayName: "Support"},
			want:      "Support",
		},
		{
			name:      "operator seen by webitel reader uses real name",
			readerIss: WebitelIssuer,
			contact:   &contactv1.Contact{Name: "Real Name", Username: "op", IssId: WebitelIssuer, ChatDisplayName: "Support"},
			want:      "Real Name",
		},
		{
			name:      "name empty falls back to username",
			readerIss: WebitelIssuer,
			contact:   &contactv1.Contact{Name: "", Username: "agent", IssId: WebitelIssuer},
			want:      "agent",
		},
		{
			name:      "operator with empty chat name and empty real name falls back to username",
			readerIss: "portal",
			contact:   &contactv1.Contact{Name: "", Username: "agent", IssId: WebitelIssuer},
			want:      "agent",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := contactDisplayName(tt.readerIss, tt.contact)
			if got != tt.want {
				t.Errorf("contactDisplayName() = %q, want %q", got, tt.want)
			}
		})
	}
}
