package service

import (
	"context"
	"log/slog"
	"slices"

	contactv1 "github.com/webitel/im-gateway-service/gen/go/contact/v1"
	"github.com/webitel/im-gateway-service/infra/auth"
	imcontact "github.com/webitel/im-gateway-service/infra/client/im-contact"
)

// Interface guard
var _ Contacter = (*ContactService)(nil)

type Contacter interface {
	SearchContact(context.Context, *contactv1.SearchContactRequest) (*contactv1.ContactList, error)
	CreateContact(context.Context, *contactv1.CreateContactRequest) (*contactv1.Contact, error)
	Locate(ctx context.Context, id string) (*contactv1.LocateContactResponse, error)
}

type contactBackend interface {
	SearchContact(ctx context.Context, req *contactv1.SearchContactRequest) (*contactv1.ContactList, error)
	CreateContact(ctx context.Context, req *contactv1.CreateContactRequest) (*contactv1.Contact, error)
	LocateContact(ctx context.Context, req *contactv1.LocateContactRequest) (*contactv1.LocateContactResponse, error)
}

type ContactService struct {
	logger        *slog.Logger
	contactClient contactBackend
	appConfig     AppConfigProvider
}

func NewContactService(logger *slog.Logger, contactClient *imcontact.Client, appConfig AppConfigProvider) *ContactService {
	return &ContactService{
		logger:        logger,
		contactClient: contactClient,
		appConfig:     appConfig,
	}
}

func (m *ContactService) SearchContact(ctx context.Context, in *contactv1.SearchContactRequest) (*contactv1.ContactList, error) {
	identity, ok := auth.GetIdentityFromContext(ctx)
	if !ok {
		return nil, auth.IdentityNotFoundErr
	}

	in.DomainId = int32(identity.GetDomainID())

	policy, err := resolveContactPolicy(ctx, m.appConfig, identity)
	if err != nil {
		return nil, err
	}

	if policy.Restricted() {
		// im-contact treats empty Ids as "no filter", so an empty intersection must not reach it.
		in.Ids = policy.AllowedIDs(in.GetIds())
		if len(in.GetIds()) == 0 {
			return &contactv1.ContactList{Page: in.GetPage()}, nil
		}
	}

	in.Fields = withDisplayNameFields(in.GetFields())

	res, err := m.contactClient.SearchContact(ctx, in)
	if err != nil {
		return nil, err
	}

	for _, c := range res.GetContacts() {
		applyDisplayName(identity.GetIssuer(), c)
	}

	return res, nil
}

func (m *ContactService) CreateContact(ctx context.Context, in *contactv1.CreateContactRequest) (*contactv1.Contact, error) {
	identity, ok := auth.GetIdentityFromContext(ctx)
	if !ok {
		return nil, auth.IdentityNotFoundErr
	}

	in.DomainId = int32(identity.GetDomainID())

	return m.contactClient.CreateContact(ctx, in)
}

func (m *ContactService) Locate(ctx context.Context, id string) (*contactv1.LocateContactResponse, error) {
	identity, ok := auth.GetIdentityFromContext(ctx)
	if !ok {
		return nil, auth.IdentityNotFoundErr
	}

	policy, err := resolveContactPolicy(ctx, m.appConfig, identity)
	if err != nil {
		return nil, err
	}

	if policy.Restricted() {
		if err := checkContactAllowed(policy, id); err != nil {
			return nil, err
		}
	}

	contact, err := m.contactClient.LocateContact(ctx, &contactv1.LocateContactRequest{
		Id:       id,
		DomainId: identity.GetDomainID(),
	})
	if err != nil {
		return nil, err
	}

	applyDisplayName(identity.GetIssuer(), contact.GetItem())

	return contact, nil
}

// withDisplayNameFields makes sure a field mask that asks for "name" also
// returns the issuer and chat display name needed to pick the name for the
// reader. An empty mask means the contact-service defaults, which have both.
func withDisplayNameFields(fields []string) []string {
	if !slices.Contains(fields, "name") {
		return fields
	}

	for _, f := range []string{"issuer_id", "chat_display_name"} {
		if !slices.Contains(fields, f) {
			fields = append(fields, f)
		}
	}

	return fields
}

// applyDisplayName replaces the contact's name with the one readerIss sees:
// an external reader gets an operator's chat display name when it is set.
func applyDisplayName(readerIss string, c *contactv1.Contact) {
	if c == nil {
		return
	}

	c.Name = displayName(readerIss, c.GetIssId(), c.GetName(), c.GetChatDisplayName())
}
