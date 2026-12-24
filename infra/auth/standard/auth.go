package standard

import (
	"cmp"
	"context"
	"log/slog"
	"slices"
	"strconv"
	"strings"

	"go.uber.org/fx"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/peer"

	"github.com/webitel/webitel-go-kit/pkg/errors"

	contactv1pb "github.com/webitel/im-gateway-service/gen/go/contact/v1"
	interfaces "github.com/webitel/im-gateway-service/infra/auth"
	authclient "github.com/webitel/im-gateway-service/infra/client/im-auth"
	contactclient "github.com/webitel/im-gateway-service/infra/client/im-contact"
	"github.com/webitel/im-gateway-service/internal/service/dto"
)

const (
	XJwtPayloadHeader string = "x-jwt-payload"
	XDeviceHeader     string = "x-webitel-device"

	// schemaBotIssuer matches service.BotIssuer; a schema id alone can equal a webitel user id.
	schemaBotIssuer = "bot"
	internalUserIss = "webitel"
)

type identityInspector interface {
	Inspect(ctx context.Context, opts ...grpc.CallOption) (*dto.Authorization, error)
}

type contactSearcher interface {
	SearchContact(ctx context.Context, req *contactv1pb.SearchContactRequest) (*contactv1pb.ContactList, error)
}

var Module = fx.Module(
	"default_auth",

	fx.Provide(
		fx.Annotate(
			New,
			fx.As(new(interfaces.Authorizer)),
		),
	),
)

// INTERFACE GUARD
var _ interfaces.Identifier = (*Identity)(nil)

type Identity struct {
	ContactID string
	DomainID  int64
	Issuer    string
	Name      string
	ChatName  string
	Via       string
	ViaName   string
	ViaType   string
	AppID     string

	Permissions []string
}

func (i *Identity) IsInternalUser() bool {
	return i.Issuer == internalUserIss
}

func (i *Identity) HasPermission(id string) bool {
	return slices.Contains(i.Permissions, id)
}

func (i *Identity) GetContactID() string {
	return i.ContactID
}

func (i *Identity) GetDomainID() int64 {
	return i.DomainID
}

func (i *Identity) GetIssuer() string {
	return i.Issuer
}

func (i *Identity) GetName() string {
	return i.Name
}

func (i *Identity) GetChatName() string {
	return i.ChatName
}

func (i *Identity) GetApplicationID() string {
	return i.AppID
}

func (i *Identity) GetVia() string {
	return i.Via
}

func (i *Identity) GetViaPtr() *string {
	var via *string
	if i.Via != "" {
		via = &i.Via
	}

	return via
}

func (i *Identity) GetViaName() string {
	return i.ViaName
}

func (i *Identity) GetViaType() string {
	return i.ViaType
}

type Authorizer struct {
	logger    *slog.Logger
	auther    identityInspector
	contacter contactSearcher
}

func New(logger *slog.Logger, auther *authclient.Client, contacter *contactclient.Client) (*Authorizer, error) {
	if auther == nil {
		return nil, errors.New("no auth client provided")
	}

	if contacter == nil {
		return nil, errors.New("no contact client provided")
	}

	return &Authorizer{
		logger:    logger,
		auther:    auther,
		contacter: contacter,
	}, nil
}

// SetIdentity resolves and sets the identity into the derived context.
func (da *Authorizer) SetIdentity(ctx context.Context) (context.Context, error) {
	if md, ok := metadata.FromIncomingContext(ctx); ok {
		if via := getHeader(md, interfaces.ViaIdentificationHeader); via != "" {
			ctx = context.WithValue(ctx, interfaces.ViaContextKey, via)
		}
	}

	updatedCtx, resolvedIdentity, err := da.resolveIdentity(ctx)
	if err != nil {
		return ctx, errors.Unauthenticated(err.Error())
	}

	newCtx := context.WithValue(updatedCtx, interfaces.AuthContextKey, resolvedIdentity)

	return newCtx, nil
}

// resolveIdentity determines identification path based on connection type and headers
func (da *Authorizer) resolveIdentity(ctx context.Context) (context.Context, *Identity, error) {
	if client, ok := peer.FromContext(ctx); ok && client.AuthInfo != nil {
		if tlsInfo, ok := client.AuthInfo.(credentials.TLSInfo); ok && len(tlsInfo.State.PeerCertificates) > 0 {
			return da.resolveServiceIdentity(ctx)
		}
	}

	return da.resolveUserIdentity(ctx)
}

func (da *Authorizer) resolveServiceIdentity(ctx context.Context) (context.Context, *Identity, error) {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return ctx, nil, errors.Forbidden("metadata required for internal identity resolve")
	}

	authType := getHeader(md, interfaces.XWebitelTypeHeader)
	switch authType {
	case string(interfaces.XWebitelTypeSchema):
		id, err := da.resolveSchemaIdentity(ctx, md)
		if err != nil {
			return ctx, nil, err
		}

		// Mark the request as coming from a trusted schema orchestrator
		// (flow_manager / call_center) over mTLS so downstream handlers may use
		// the system path when acting on threads the caller is not a member of
		// (e.g. queue assignment after a transfer removed the previous member).
		ctx = interfaces.WithAuthType(ctx, interfaces.XWebitelTypeSchema)

		return ctx, id, nil
	case string(interfaces.XWebitelTypeEngine):
		ctx, id, err := da.resolveUserIdentity(ctx)
		if err != nil {
			return ctx, nil, err
		}

		// Same system-path marking as the schema branch, for engine callers.
		ctx = interfaces.WithAuthType(ctx, interfaces.XWebitelTypeEngine)

		return ctx, id, nil
	case string(interfaces.XWebitelTypeProvider):
		id, err := da.resolveProviderIdentity(ctx, md)

		return ctx, id, err
	default:
		return ctx, nil, errors.Forbidden("unsupported auth type")
	}
}

func (da *Authorizer) resolveProviderIdentity(ctx context.Context, md metadata.MD) (*Identity, error) {
	rawProvider := getHeader(md, interfaces.ProviderIdentificationHeader)
	if rawProvider == "" {
		return nil, errors.Forbidden("provider identification header required")
	}

	viaID := getHeader(md, interfaces.ViaIdentificationHeader)

	domainID, sub, err := splitDomainAndSub(rawProvider)
	if err != nil {
		return nil, err
	}

	if domainID == 0 || sub == "" {
		return nil, errors.Forbidden("provider header format: {domain_id}.{external_id} required")
	}

	res, err := da.contacter.SearchContact(ctx, &contactv1pb.SearchContactRequest{
		Via:      viaID,
		Subjects: []string{sub},
		DomainId: int32(domainID),
		Size:     1,
	})

	if err != nil || len(res.GetContacts()) == 0 {
		return nil, errors.NotFound("provider contact not found")
	}

	contact := res.GetContacts()[0]

	return &Identity{
		ContactID: contact.GetId(),
		DomainID:  domainID,
		Name:      cmp.Or(contact.GetName(), contact.GetUsername(), "Provider"),
		Via:       viaID,
		ViaName:   interfaces.BinaryHeader(md, interfaces.ViaNameIdentificationHeader),
		ViaType:   getHeader(md, interfaces.ViaTypeIdentificationHeader),
	}, nil
}

func (da *Authorizer) resolveSchemaIdentity(ctx context.Context, md metadata.MD) (*Identity, error) {
	rawSchema := getHeader(md, interfaces.SchemaIdentificationHeader)
	if rawSchema == "" {
		return nil, errors.Forbidden("special header required")
	}

	domainID, sub, err := splitDomainAndSub(rawSchema)
	if err != nil {
		return nil, err
	}

	if domainID == 0 || sub == "" {
		return nil, errors.Forbidden("special header format: {domain_id}.{flow_id} required")
	}

	res, err := da.contacter.SearchContact(ctx, &contactv1pb.SearchContactRequest{
		IssId:    []string{schemaBotIssuer},
		Subjects: []string{sub},
		DomainId: int32(domainID),
		Size:     1,
	})

	if err != nil || len(res.GetContacts()) == 0 {
		return nil, errors.NotFound("bot contact not found")
	}

	return &Identity{
		ContactID: res.GetContacts()[0].GetId(),
		DomainID:  domainID,
		Name:      cmp.Or(res.GetContacts()[0].GetName(), res.GetContacts()[0].GetUsername(), "Unknown"),
	}, nil
}

func (da *Authorizer) propogateDeviceToOutgoingContext(ctx context.Context, md metadata.MD) context.Context {
	if devicePayload := md.Get(XDeviceHeader); len(devicePayload) != 0 {
		device := devicePayload[0]
		newCtx := metadata.AppendToOutgoingContext(ctx, XDeviceHeader, device)

		return newCtx
	}

	return ctx
}

func (da *Authorizer) resolveUserIdentity(ctx context.Context) (context.Context, *Identity, error) {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return ctx, nil, errors.Forbidden("metadata required for user identity resolve")
	}

	md.Delete(XJwtPayloadHeader)
	ctx = metadata.NewIncomingContext(ctx, md)

	var responseHeader metadata.MD

	auth, err := da.auther.Inspect(metadata.NewOutgoingContext(ctx, md), grpc.Header(&responseHeader))
	if err != nil {
		return ctx, nil, err
	}

	contact := auth.Contact
	if contact == nil {
		return ctx, nil, errors.Forbidden("no contact info in authorization")
	}

	if jwtValues := responseHeader.Get(XJwtPayloadHeader); len(jwtValues) > 0 {
		jwtPayload := jwtValues[0]

		md.Set(XJwtPayloadHeader, jwtPayload)
		ctx = metadata.NewIncomingContext(ctx, md)

		ctx = metadata.AppendToOutgoingContext(ctx, XJwtPayloadHeader, jwtPayload)
	}

	ctx = da.propogateDeviceToOutgoingContext(ctx, md)

	identity := &Identity{
		ContactID: contact.Id,
		DomainID:  auth.Dc,
		Issuer:    auth.Contact.Iss,
		Name:      cmp.Or(contact.Name, contact.GivenName, contact.Username, "Unknown"),
		ChatName:  contact.ChatName,
		AppID:     auth.AppId,

		Permissions: auth.Permissions,
	}

	return ctx, identity, nil
}

// --- Internal Helpers ---

func splitDomainAndSub(raw string) (int64, string, error) {
	if raw == "" {
		return 0, "", errors.New("empty domain")
	}

	parts := strings.SplitN(raw, ".", 2)

	domainID, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return 0, "", err
	}

	if len(parts) < 2 {
		return domainID, "", nil
	}

	return domainID, parts[1], nil
}

func getHeader(md metadata.MD, key string) string {
	if vals := md.Get(key); len(vals) > 0 {
		return vals[0]
	}

	return ""
}
