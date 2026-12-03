package service

import (
	"cmp"

	contactv1 "github.com/webitel/im-gateway-service/gen/go/contact/v1"
)

// displayName returns the name a reader sees for a contact. External readers
// (non-empty issuer other than "webitel") see an operator's (contact issuer
// "webitel") chat display name when it is set; webitel readers and system
// calls (empty issuer) see the real name.
func displayName(readerIss, contactIss, name, chatName string) string {
	if readerIss != "" && readerIss != WebitelIssuer && contactIss == WebitelIssuer {
		return cmp.Or(chatName, name)
	}

	return name
}

// contactDisplayName applies displayName to a contact card, falling back to its username.
func contactDisplayName(readerIss string, c *contactv1.Contact) string {
	return cmp.Or(displayName(readerIss, c.GetIssId(), c.GetName(), c.GetChatDisplayName()), c.GetUsername())
}

// contactRealName is the real (internal) name of a contact sent to thread-service
// in threadv1.Identity.Name: name, then username, then NoNameRecipient. The chat
// display name travels separately in Identity.ChatName.
func contactRealName(c *contactv1.Contact) string {
	return cmp.Or(c.GetName(), c.GetUsername(), NoNameRecipient)
}
