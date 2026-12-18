package imauth

import (
	"context"
	"fmt"
	"log/slog"

	"google.golang.org/grpc"

	"github.com/webitel/webitel-go-kit/infra/discovery"
	rpc "github.com/webitel/webitel-go-kit/infra/transport/gRPC"

	authv1 "github.com/webitel/im-gateway-service/gen/go/auth/v1"
	webitel "github.com/webitel/im-gateway-service/infra/client"
	"github.com/webitel/im-gateway-service/infra/client/im-auth/mapper"
	"github.com/webitel/im-gateway-service/infra/client/im-auth/mapper/generated"
	infratls "github.com/webitel/im-gateway-service/infra/tls"
	"github.com/webitel/im-gateway-service/internal/service/dto"
)

const ServiceName string = "im-account-service"

type Client struct {
	logger    *slog.Logger
	rpc       *rpc.Client[authv1.AccountClient]
	inMapper  mapper.InMapper
	outMapper mapper.OutMapper
}

// New initializes a resilient gRPC client for the Auth service.
func New(logger *slog.Logger, discovery discovery.DiscoveryProvider, tls *infratls.Config) (*Client, error) {
	factory := func(conn *grpc.ClientConn) authv1.AccountClient {
		return authv1.NewAccountClient(conn)
	}

	c, err := webitel.New(logger, discovery, ServiceName, tls, factory)
	if err != nil {
		return nil, fmt.Errorf("[im-auth-client] initialization failed: %w", err)
	}

	return &Client{
		logger:    logger,
		rpc:       c,
		inMapper:  &generated.InMapperImpl{},
		outMapper: &generated.OutMapperImpl{},
	}, nil
}

// Inspect validates the access token.
func (c *Client) Inspect(ctx context.Context, opts ...grpc.CallOption) (*dto.Authorization, error) {
	var resp *authv1.Authorization

	err := c.rpc.Execute(ctx, func(api authv1.AccountClient) error {
		var err error

		resp, err = api.Inspect(ctx, &authv1.InspectRequest{}, opts...)

		return err
	})
	if err != nil {
		return nil, err
	}

	return c.inMapper.ToAuthorization(resp)
}

func (c *Client) Token(ctx context.Context, in *dto.TokenRequest, opts ...grpc.CallOption) (*dto.Authorization, error) {
	var (
		resp *authv1.Authorization
		req  = c.outMapper.ToTokenRequest(in)
	)

	err := mapper.SetTokenGrant(req, in.GrantType)
	if err != nil {
		return nil, err
	}

	err = c.rpc.Execute(ctx, func(api authv1.AccountClient) error {
		var err error

		resp, err = api.Token(ctx, req, opts...)

		return err
	})
	if err != nil {
		return nil, processTokenError(ctx, c.logger, err)
	}

	return c.inMapper.ToAuthorization(resp)
}

// LinkIdentity links the anonymous (guest) Contact to the authenticated (JWT) Contact.
// The customer JWT, client and device are passed in the outgoing context headers.
func (c *Client) LinkIdentity(ctx context.Context, in *dto.LinkIdentityRequest, opts ...grpc.CallOption) (*dto.LinkIdentityResult, error) {
	var resp *authv1.LinkIdentityResponse

	err := c.rpc.Execute(ctx, func(api authv1.AccountClient) error {
		var err error

		resp, err = api.LinkIdentity(ctx, &authv1.LinkIdentityRequest{
			GuestAccessToken: in.GuestAccessToken,
			State:            in.State,
		}, opts...)

		return err
	})
	if err != nil {
		return nil, err
	}

	authN, err := c.inMapper.ToAuthorization(resp.GetAuthorization())
	if err != nil {
		return nil, err
	}

	source, err := c.inMapper.ToAuthContact(resp.GetSource())
	if err != nil {
		return nil, err
	}

	target, err := c.inMapper.ToAuthContact(resp.GetTarget())
	if err != nil {
		return nil, err
	}

	return &dto.LinkIdentityResult{
		Authorization: authN,
		Source:        source,
		Target:        target,
		AlreadyLinked: resp.GetAlreadyLinked(),
		Pending:       resp.GetPending(),
	}, nil
}

func (c *Client) Logout(ctx context.Context, opts ...grpc.CallOption) error {
	err := c.rpc.Execute(ctx, func(api authv1.AccountClient) error {
		var err error

		_, err = api.Logout(ctx, &authv1.LogoutRequest{}, opts...)

		return err
	})

	return err
}

// RegisterDevice registers a device for PUSH notifications.
func (c *Client) RegisterDevice(ctx context.Context, in *dto.RegisterDeviceRequest, opts ...grpc.CallOption) error {
	req := c.outMapper.ToRegisterDeviceRequest(in)

	return c.rpc.Execute(ctx, func(api authv1.AccountClient) error {
		_, err := api.RegisterDevice(ctx, req, opts...)

		return err
	})
}

// UnregisterDevice removes a device PUSH subscription.
func (c *Client) UnregisterDevice(ctx context.Context, in *dto.UnregisterDeviceRequest, opts ...grpc.CallOption) error {
	req := c.outMapper.ToUnregisterDeviceRequest(in)

	return c.rpc.Execute(ctx, func(api authv1.AccountClient) error {
		_, err := api.UnregisterDevice(ctx, req, opts...)

		return err
	})
}

func (c *Client) GetAuthorizations(ctx context.Context, in *authv1.GetAuthorizationRequest, opts ...grpc.CallOption) (*authv1.AuthorizationList, error) {
	var response *authv1.AuthorizationList

	err := c.rpc.Execute(ctx, func(ac authv1.AccountClient) error {
		var err error

		response, err = ac.GetAuthorizations(ctx, in, opts...)

		return err
	})
	if err != nil {
		return nil, err
	}

	return response, nil
}

func (c *Client) Close() error {
	if c.rpc != nil {
		return c.rpc.Close()
	}

	return nil
}

func (c *Client) GetWebPushKey(ctx context.Context, opts ...grpc.CallOption) (string, error) {
	var key string

	err := c.rpc.Execute(ctx, func(api authv1.AccountClient) error {
		res, err := api.GetWebPushKey(ctx, &authv1.GetWebPushKeyRequest{}, opts...)
		if err != nil {
			return err
		}

		key = res.GetPublicKey()

		return nil
	})

	return key, err
}
