package grpc

import (
	"context"
	"log/slog"

	"google.golang.org/grpc/metadata"

	"github.com/webitel/webitel-go-kit/pkg/errors"

	impb "github.com/webitel/im-gateway-service/gen/go/gateway/v1"
	"github.com/webitel/im-gateway-service/internal/handler/grpc/mapper"
	"github.com/webitel/im-gateway-service/internal/handler/grpc/mapper/generated"
	"github.com/webitel/im-gateway-service/internal/service"
	"github.com/webitel/im-gateway-service/internal/service/dto"
)

var _ impb.AccountServer = (*AccountService)(nil)

type AccountService struct {
	impb.UnimplementedAccountServer

	logger    *slog.Logger
	accounter service.Accounter
	outMapper mapper.AccountToPbMapper
	inMapper  mapper.AccountToDtoMapper
}

func (a *AccountService) Token(ctx context.Context, request *impb.TokenRequest) (*impb.Authorization, error) {
	req := a.inMapper.ToTokenRequest(request)
	req.GrantType = mapper.ParseGrantType(request)

	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return nil, errors.New("headers required for token")
	}

	req.Headers = md

	auth, err := a.accounter.Token(ctx, req)
	if err != nil {
		return nil, err
	}

	return a.outMapper.ToAuthorization(auth)
}

// LinkIdentity links the anonymous (guest) identity to the authenticated (JWT) Contact.
// Authenticated: the customer JWT (X-Webitel-Access) resolves the target identity.
func (a *AccountService) LinkIdentity(ctx context.Context, request *impb.LinkIdentityRequest) (*impb.LinkIdentityResponse, error) {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return nil, errors.Forbidden("link identity failed, headers required")
	}

	res, err := a.accounter.LinkIdentity(ctx, &dto.LinkIdentityRequest{
		GuestAccessToken: request.GetGuestAccessToken(),
		State:            request.GetState(),
		Headers:          md,
	})
	if err != nil {
		return nil, err
	}

	authN, err := a.outMapper.ToAuthorization(res.Authorization)
	if err != nil {
		return nil, err
	}

	source, err := a.outMapper.ToAuthContact(res.Source)
	if err != nil {
		return nil, err
	}

	target, err := a.outMapper.ToAuthContact(res.Target)
	if err != nil {
		return nil, err
	}

	return &impb.LinkIdentityResponse{
		Authorization: authN,
		Source:        source,
		Target:        target,
		AlreadyLinked: res.AlreadyLinked,
		Pending:       res.Pending,
	}, nil
}

func (a *AccountService) Logout(ctx context.Context, _ *impb.LogoutRequest) (*impb.LogoutResponse, error) {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return nil, errors.Forbidden("logout failed, headers required")
	}

	err := a.accounter.Logout(ctx, md)

	return nil, err
}

func (a *AccountService) Inspect(ctx context.Context, _ *impb.InspectRequest) (*impb.Authorization, error) {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return nil, errors.Forbidden("inspect failed, headers required")
	}

	auth, err := a.accounter.Inspect(ctx, md)
	if err != nil {
		return nil, err
	}

	return a.outMapper.ToAuthorization(auth)
}

func (a *AccountService) RegisterDevice(ctx context.Context, request *impb.RegisterDeviceRequest) (*impb.RegisterDeviceResponse, error) {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return nil, errors.Forbidden("register device failed, headers required")
	}

	err := a.accounter.RegisterDevice(ctx, md, a.inMapper.ToRegisterDeviceRequest(request))
	if err != nil {
		return nil, err
	}

	return &impb.RegisterDeviceResponse{}, nil
}

func (a *AccountService) UnregisterDevice(ctx context.Context, request *impb.UnregisterDeviceRequest) (*impb.UnregisterDeviceResponse, error) {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return nil, errors.Forbidden("unregister device failed, headers required")
	}

	err := a.accounter.UnregisterDevice(ctx, md, a.inMapper.ToUnregisterDeviceRequest(request))
	if err != nil {
		return nil, err
	}

	return &impb.UnregisterDeviceResponse{}, nil
}

func (a *AccountService) AccountGetAuthorizations(ctx context.Context, request *impb.AccountGetAuthorizationsRequest) (*impb.AccountGetAuthorizationsResponse, error) {
	response, err := a.accounter.GetAuthorizations(ctx, request)
	if err != nil {
		return nil, err
	}

	return response, nil
}

func NewAccountService(logger *slog.Logger, accounter service.Accounter) *AccountService {
	return &AccountService{
		logger:    logger,
		accounter: accounter,
		inMapper:  &generated.AccountToDtoMapperImpl{},
		outMapper: &generated.AccountToPbMapperImpl{},
	}
}

func (a *AccountService) GetWebPushKey(ctx context.Context, _ *impb.GetWebPushKeyRequest) (*impb.GetWebPushKeyResponse, error) {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return nil, errors.Forbidden("get web push key failed, headers required")
	}

	return a.accounter.GetWebPushKey(ctx, md)
}
