package standard

import (
	"context"
	"slices"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"

	"github.com/webitel/webitel-go-kit/pkg/errors"

	contactv1pb "github.com/webitel/im-gateway-service/gen/go/contact/v1"
	interfaces "github.com/webitel/im-gateway-service/infra/auth"
)

// fakeContacts filters like im-contact search and returns matches oldest first.
type fakeContacts struct {
	contacts []*contactv1pb.Contact
	requests []*contactv1pb.SearchContactRequest
}

func (f *fakeContacts) SearchContact(_ context.Context, req *contactv1pb.SearchContactRequest) (*contactv1pb.ContactList, error) {
	f.requests = append(f.requests, req)

	var out []*contactv1pb.Contact

	for _, c := range f.contacts {
		if req.GetDomainId() != 0 && c.GetDomainId() != req.GetDomainId() {
			continue
		}

		if len(req.GetIssId()) > 0 && !slices.Contains(req.GetIssId(), c.GetIssId()) {
			continue
		}

		if len(req.GetSubjects()) > 0 && !slices.Contains(req.GetSubjects(), c.GetSubject()) {
			continue
		}

		out = append(out, c)
	}

	if size := int(req.GetSize()); size > 0 && len(out) > size {
		out = out[:size]
	}

	return &contactv1pb.ContactList{Contacts: out}, nil
}

func schemaMD(raw string) metadata.MD {
	return metadata.Pairs(
		interfaces.XWebitelTypeHeader, string(interfaces.XWebitelTypeSchema),
		interfaces.SchemaIdentificationHeader, raw,
	)
}

func TestResolveSchemaIdentity_PicksBotOverUserWithSameSubject(t *testing.T) {
	t.Parallel()

	const (
		userID = "00000000-0000-7000-8000-000000000001"
		botID  = "00000000-0000-7000-8000-000000000002"
	)

	contacts := &fakeContacts{contacts: []*contactv1pb.Contact{
		{Id: userID, DomainId: 1, IssId: "webitel", Type: "webitel", Subject: "421", Name: "Test User"},
		{Id: botID, DomainId: 1, IssId: "bot", Type: "bot", Subject: "421", Name: "Test Bot", IsBot: true},
	}}
	da := &Authorizer{contacter: contacts}

	id, err := da.resolveSchemaIdentity(context.Background(), schemaMD("1.421"))
	if err != nil {
		t.Fatalf("resolveSchemaIdentity() error = %v", err)
	}

	if id.ContactID != botID {
		t.Fatalf("ContactID = %q, want bot %q", id.ContactID, botID)
	}

	if id.DomainID != 1 {
		t.Fatalf("DomainID = %d, want 1", id.DomainID)
	}

	if got := contacts.requests[0].GetIssId(); !slices.Equal(got, []string{schemaBotIssuer}) {
		t.Fatalf("search iss_id = %v, want [%s]", got, schemaBotIssuer)
	}
}

func TestResolveSchemaIdentity_NotFoundWithoutBot(t *testing.T) {
	t.Parallel()

	contacts := &fakeContacts{contacts: []*contactv1pb.Contact{
		{Id: "00000000-0000-7000-8000-000000000001", DomainId: 1, IssId: "webitel", Type: "webitel", Subject: "421"},
	}}
	da := &Authorizer{contacter: contacts}

	id, err := da.resolveSchemaIdentity(context.Background(), schemaMD("1.421"))
	if code := errors.Code(err); code != codes.NotFound {
		t.Fatalf("resolveSchemaIdentity() = %+v, code %v, want NotFound", id, code)
	}

	if got := contacts.requests[0].GetIssId(); !slices.Equal(got, []string{schemaBotIssuer}) {
		t.Fatalf("search iss_id = %v, want [%s]", got, schemaBotIssuer)
	}
}

func TestResolveSchemaIdentity_ScopedToHeaderDomain(t *testing.T) {
	t.Parallel()

	const botID = "00000000-0000-7000-8000-000000000003"

	da := &Authorizer{contacter: &fakeContacts{contacts: []*contactv1pb.Contact{
		{Id: "00000000-0000-7000-8000-000000000004", DomainId: 2, IssId: "bot", Subject: "421", IsBot: true},
		{Id: botID, DomainId: 1, IssId: "bot", Subject: "421", IsBot: true},
	}}}

	id, err := da.resolveSchemaIdentity(context.Background(), schemaMD("1.421"))
	if err != nil {
		t.Fatalf("resolveSchemaIdentity() error = %v", err)
	}

	if id.ContactID != botID {
		t.Fatalf("ContactID = %q, want %q", id.ContactID, botID)
	}
}
