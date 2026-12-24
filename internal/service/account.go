package service

import (
	"cmp"
	"context"
	"log/slog"

	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"

	"github.com/webitel/webitel-go-kit/pkg/errors"

	"github.com/webitel/im-gateway-service/gen/go/auth/v1"
	contactv1 "github.com/webitel/im-gateway-service/gen/go/contact/v1"
	impb "github.com/webitel/im-gateway-service/gen/go/gateway/v1"
	threadv1 "github.com/webitel/im-gateway-service/gen/go/thread/v1"
	stdauth "github.com/webitel/im-gateway-service/infra/auth"
	imauth "github.com/webitel/im-gateway-service/infra/client/im-auth"
	imcontact "github.com/webitel/im-gateway-service/infra/client/im-contact"
	imthread "github.com/webitel/im-gateway-service/infra/client/im-thread"
	"github.com/webitel/im-gateway-service/internal/handler/grpc/mapper"
	"github.com/webitel/im-gateway-service/internal/service/dto"
)

const forwardedUserAgentHeader = "x-forwarded-user-agent"

func withForwardedUserAgent(headers metadata.MD) metadata.MD {
	if headers == nil {
		return headers
	}

	if len(headers.Get(forwardedUserAgentHeader)) > 0 {
		return headers // already forwarded by an upstream hop
	}

	ua := headers.Get("user-agent")
	if len(ua) == 0 {
		return headers
	}

	headers = headers.Copy()
	headers.Set(forwardedUserAgentHeader, ua[len(ua)-1])

	return headers
}

var _ Accounter = (*AccountService)(nil)

// Accounter defines the behavior for session validation.
type Accounter interface {
	Token(ctx context.Context, request *dto.TokenRequest) (*dto.Authorization, error)
	Inspect(ctx context.Context, headers metadata.MD) (*dto.Authorization, error)
	Logout(ctx context.Context, headers metadata.MD) error
	RegisterDevice(ctx context.Context, headers metadata.MD, request *dto.RegisterDeviceRequest) error
	UnregisterDevice(ctx context.Context, headers metadata.MD, request *dto.UnregisterDeviceRequest) error
	GetWebPushKey(ctx context.Context, headers metadata.MD) (*impb.GetWebPushKeyResponse, error)
	GetAuthorizations(ctx context.Context, request *impb.AccountGetAuthorizationsRequest) (*impb.AccountGetAuthorizationsResponse, error)
	LinkIdentity(ctx context.Context, request *dto.LinkIdentityRequest) (*dto.LinkIdentityResult, error)
}

// accountAuthClient is the im-account-service (Account API) client used by AccountService.
type accountAuthClient interface {
	Token(ctx context.Context, in *dto.TokenRequest, opts ...grpc.CallOption) (*dto.Authorization, error)
	Inspect(ctx context.Context, opts ...grpc.CallOption) (*dto.Authorization, error)
	Logout(ctx context.Context, opts ...grpc.CallOption) error
	RegisterDevice(ctx context.Context, in *dto.RegisterDeviceRequest, opts ...grpc.CallOption) error
	UnregisterDevice(ctx context.Context, in *dto.UnregisterDeviceRequest, opts ...grpc.CallOption) error
	GetWebPushKey(ctx context.Context, opts ...grpc.CallOption) (string, error)
	GetAuthorizations(ctx context.Context, in *auth.GetAuthorizationRequest, opts ...grpc.CallOption) (*auth.AuthorizationList, error)
	LinkIdentity(ctx context.Context, in *dto.LinkIdentityRequest, opts ...grpc.CallOption) (*dto.LinkIdentityResult, error)
}

// accountContactClient is the im-contact-service client used by AccountService.
type accountContactClient interface {
	SearchContact(ctx context.Context, req *contactv1.SearchContactRequest) (*contactv1.ContactList, error)
	CompleteContactLink(ctx context.Context, req *contactv1.CompleteContactLinkRequest) (*contactv1.ContactLink, error)
}

// contactThreadMerger hands over thread membership of a linked guest contact (im-thread-service).
type contactThreadMerger interface {
	MergeContactThreads(ctx context.Context, req *threadv1.MergeContactThreadsRequest) (*threadv1.MergeContactThreadsResponse, error)
}

type AccountService struct {
	logger        *slog.Logger
	client        accountAuthClient
	contactClient accountContactClient
	threadClient  contactThreadMerger
}

func (s *AccountService) GetAuthorizations(ctx context.Context, request *impb.AccountGetAuthorizationsRequest) (*impb.AccountGetAuthorizationsResponse, error) {
	session, ok := stdauth.GetIdentityFromContext(ctx)
	if !ok {
		return nil, stdauth.IdentityNotFoundErr
	}

	ouboundRequest := &auth.GetAuthorizationRequest{Dc: session.GetDomainID()}

	mapper.ConvertByProtoReflect(request.ProtoReflect(), ouboundRequest.ProtoReflect())

	internalResponse, err := s.client.GetAuthorizations(ctx, ouboundRequest)
	if err != nil {
		return nil, err
	}

	parsed := &impb.AccountGetAuthorizationsResponse{}
	mapper.ConvertByProtoReflect(internalResponse.ProtoReflect(), parsed.ProtoReflect())

	return parsed, nil
}

func NewAccountService(
	logger *slog.Logger,
	client *imauth.Client,
	contactClient *imcontact.Client,
	threadClient *imthread.ThreadClient,
) *AccountService {
	return &AccountService{
		logger:        logger.With(slog.String("component", "account_service")),
		client:        client,
		contactClient: contactClient,
		threadClient:  threadClient,
	}
}

func (s *AccountService) Inspect(ctx context.Context, headers metadata.MD) (*dto.Authorization, error) {
	if headers == nil {
		return nil, errors.New("headers required for inspect")
	}

	outCtx := metadata.NewOutgoingContext(ctx, withForwardedUserAgent(headers))

	auth, err := s.client.Inspect(outCtx)
	if err != nil {
		return nil, err
	}

	s.enrichContactType(ctx, auth)

	return auth, nil
}

func (s *AccountService) Token(ctx context.Context, request *dto.TokenRequest) (*dto.Authorization, error) {
	if len(request.Headers) == 0 {
		return nil, errors.New("headers required for token")
	}

	// Token is not covered by the auth interceptor, which drops this header for other methods.
	headers := request.Headers.Copy()
	headers.Delete(xJwtPayloadHeader)

	outCtx := metadata.NewOutgoingContext(ctx, withForwardedUserAgent(headers))

	auth, err := s.client.Token(outCtx, request)
	if err != nil {
		return nil, err
	}

	s.enrichContactType(ctx, auth)

	return auth, nil
}

// LinkIdentity links the anonymous (guest) Contact to the authenticated (JWT) Contact
// and completes the hand-over. Steps, each idempotent:
//  1. im-account-service records the link (pending) and revokes the guest session;
//  2. im-thread-service hands the guest thread membership over to the target contact;
//  3. im-contact-service marks the link completed.
//
// When step 2 or 3 fails the error is returned: the link stays pending, and the client
// retries LinkIdentity with the customer JWT only (no guest token), which resumes it.
func (s *AccountService) LinkIdentity(ctx context.Context, request *dto.LinkIdentityRequest) (*dto.LinkIdentityResult, error) {
	if request == nil || len(request.Headers) == 0 {
		return nil, errors.New("headers required for link identity")
	}

	outCtx := metadata.NewOutgoingContext(ctx, withForwardedUserAgent(request.Headers))

	res, err := s.client.LinkIdentity(outCtx, request)
	if err != nil {
		return nil, err
	}

	if res.Source == nil || res.Target == nil {
		return nil, errors.New("link identity: source or target contact missing in response")
	}

	dc := cmp.Or(res.Target.Dc, res.Source.Dc)
	if res.Authorization != nil {
		dc = cmp.Or(res.Authorization.Dc, dc)
	}

	domainID, err := dcInt32(dc)
	if err != nil {
		return nil, err
	}

	log := s.logger.With(
		slog.Int64("domain_id", dc),
		slog.String("source_contact_id", res.Source.Id),
		slog.String("target_contact_id", res.Target.Id),
	)

	// Completed earlier and no guest session presented: nothing left to hand over.
	// With a guest session the guest may have opened new threads after the link
	// was completed (same guest identity, new token), so the merge runs again;
	// it is idempotent for the threads handed over before.
	completed := res.AlreadyLinked && !res.Pending
	if completed && request.GuestAccessToken == "" {
		s.enrichContactTypes(ctx, dc, res.Source, res.Target)

		return res, nil
	}

	appID := res.Target.App
	if res.Authorization != nil {
		appID = cmp.Or(res.Authorization.AppId, appID)
	}

	// The hand-over runs as a service call: drop the caller's outgoing metadata
	// (x-jwt-payload with the end-user JWT claims, device) so none of it ends up
	// in the system messages metadata. Cancellation and deadline are kept.
	svcCtx := metadata.NewOutgoingContext(ctx, metadata.MD{})

	merged, err := s.threadClient.MergeContactThreads(svcCtx, &threadv1.MergeContactThreadsRequest{
		DomainId:        domainID,
		SourceContactId: res.Source.Id,
		TargetContactId: res.Target.Id,
		SourceSub:       res.Source.Sub,
		SourceIss:       res.Source.Iss,
		TargetSub:       res.Target.Sub,
		TargetIss:       res.Target.Iss,
		TargetName:      authContactName(res.Target),
		AppId:           appID,
	})
	if err != nil {
		log.Error("LINK_IDENTITY: merge contact threads failed; link stays pending", slog.Any("err", err))

		return nil, err
	}

	if !completed {
		_, err = s.contactClient.CompleteContactLink(svcCtx, &contactv1.CompleteContactLinkRequest{
			DomainId: domainID,
			SourceId: res.Source.Id,
		})
		if err != nil {
			log.Error("LINK_IDENTITY: complete contact link failed; link stays pending", slog.Any("err", err))

			return nil, err
		}
	}

	log.Info("LINK_IDENTITY: completed", slog.Int("threads", len(merged.GetResults())))

	res.Pending = false

	s.enrichContactTypes(ctx, dc, res.Source, res.Target)

	return res, nil
}

// authContactName is the display name of the contact, resolved like the
// session identity name (infra/auth/standard).
func authContactName(c *dto.AuthContact) string {
	return cmp.Or(c.Name, c.GivenName, c.Username)
}

// enrichContactType fetches contact.type from the contact service and sets it on the authorization.
// The auth service does not populate this field, so we look it up by contact ID.
func (s *AccountService) enrichContactType(ctx context.Context, auth *dto.Authorization) {
	if auth == nil {
		return
	}

	s.enrichContactTypes(ctx, auth.Dc, auth.Contact)
}

// enrichContactTypes fetches contact.type of the given contacts with a single lookup.
// Best effort: on lookup failure types stay unset.
func (s *AccountService) enrichContactTypes(ctx context.Context, dc int64, contacts ...*dto.AuthContact) {
	byID := make(map[string][]*dto.AuthContact, len(contacts))
	ids := make([]string, 0, len(contacts))

	for _, c := range contacts {
		if c == nil || c.Id == "" {
			continue
		}

		if _, seen := byID[c.Id]; !seen {
			ids = append(ids, c.Id)
		}

		byID[c.Id] = append(byID[c.Id], c)
	}

	if len(ids) == 0 {
		return
	}

	domainID, err := dcInt32(dc)
	if err != nil {
		return
	}

	res, err := s.contactClient.SearchContact(ctx, &contactv1.SearchContactRequest{
		Ids:      ids,
		Fields:   []string{"id", "type"},
		DomainId: domainID,
		Size:     sizeInt32(len(ids)),
	})
	if err != nil {
		return
	}

	for _, found := range res.GetContacts() {
		for _, c := range byID[found.GetId()] {
			c.Type = found.GetType()
		}
	}
}

func (s *AccountService) Logout(ctx context.Context, headers metadata.MD) error {
	if headers == nil {
		return errors.New("headers required for logout")
	}

	outCtx := metadata.NewOutgoingContext(ctx, withForwardedUserAgent(headers))

	return s.client.Logout(outCtx)
}

func (s *AccountService) RegisterDevice(ctx context.Context, headers metadata.MD, request *dto.RegisterDeviceRequest) error {
	if headers == nil {
		return errors.New("headers required for register device")
	}

	outCtx := metadata.NewOutgoingContext(ctx, withForwardedUserAgent(headers))

	return s.client.RegisterDevice(outCtx, request)
}

func (s *AccountService) UnregisterDevice(ctx context.Context, headers metadata.MD, request *dto.UnregisterDeviceRequest) error {
	if headers == nil {
		return errors.New("headers required for unregister device")
	}

	outCtx := metadata.NewOutgoingContext(ctx, withForwardedUserAgent(headers))

	return s.client.UnregisterDevice(outCtx, request)
}

func (s *AccountService) GetWebPushKey(ctx context.Context, headers metadata.MD) (*impb.GetWebPushKeyResponse, error) {
	if headers == nil {
		return nil, errors.New("headers required for get web push key")
	}

	outCtx := metadata.NewOutgoingContext(ctx, withForwardedUserAgent(headers))

	key, err := s.client.GetWebPushKey(outCtx)
	if err != nil {
		return nil, err
	}

	return &impb.GetWebPushKeyResponse{PublicKey: key}, nil
}
