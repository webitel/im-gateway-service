package imthread

import (
	"context"
	"log/slog"

	"google.golang.org/grpc"

	"github.com/webitel/webitel-go-kit/infra/discovery"
	rpc "github.com/webitel/webitel-go-kit/infra/transport/gRPC"

	threadv1 "github.com/webitel/im-gateway-service/gen/go/thread/v1"
	webitel "github.com/webitel/im-gateway-service/infra/client"
	infratls "github.com/webitel/im-gateway-service/infra/tls"
)

type ThreadClient struct {
	logger *slog.Logger

	rpc *rpc.Client[threadv1.ThreadManagementClient]
}

func NewThreadClient(logger *slog.Logger, discovery discovery.DiscoveryProvider, tls *infratls.Config) (*ThreadClient, error) {
	log := logger.With(slog.String("component", "im-thread-management-client"))

	factory := func(conn *grpc.ClientConn) threadv1.ThreadManagementClient {
		return threadv1.NewThreadManagementClient(conn)
	}

	c, err := webitel.New(log, discovery, ServiceName, tls, factory)
	if err != nil {
		log.Error("initialization failed", slog.Any("error", err))

		return nil, err
	}

	return &ThreadClient{
		logger: log,
		rpc:    c,
	}, err
}

func (c *ThreadClient) Search(ctx context.Context, searchQuery *threadv1.ThreadSearchRequest) (*threadv1.SearchThreadResponse, error) {
	log := c.logger.With(
		slog.Any("domain_ids", searchQuery.GetDomainIds()),
		slog.Any("member_ids", searchQuery.GetMemberIds()),
	)

	var (
		err  error
		resp *threadv1.SearchThreadResponse
	)

	err = c.rpc.Execute(ctx, func(tmc threadv1.ThreadManagementClient) error {
		resp, err = tmc.Search(ctx, searchQuery)

		return err
	})
	if err != nil {
		log.Error("failed to fetch thread information from provider", slog.Any("error", err))

		return nil, err
	}

	return resp, nil
}

func (c *ThreadClient) GetCounters(ctx context.Context, req *threadv1.GetCountersRequest) (*threadv1.GetCountersResponse, error) {
	var (
		err  error
		resp *threadv1.GetCountersResponse
	)

	err = c.rpc.Execute(ctx, func(tmc threadv1.ThreadManagementClient) error {
		resp, err = tmc.GetCounters(ctx, req)

		return err
	})
	if err != nil {
		c.logger.Error("failed to fetch thread counters", slog.Any("error", err), slog.Int("domain_id", int(req.GetDomainId())))

		return nil, err
	}

	return resp, nil
}

func (c *ThreadClient) SearchLeft(ctx context.Context, req *threadv1.SearchLeftRequest) (*threadv1.SearchLeftResponse, error) {
	log := c.logger.With(
		slog.Any("domain_id", req.GetDomainId()),
		slog.Any("member_id", req.GetMemberId()),
	)

	var (
		err  error
		resp *threadv1.SearchLeftResponse
	)

	err = c.rpc.Execute(ctx, func(tmc threadv1.ThreadManagementClient) error {
		resp, err = tmc.SearchLeft(ctx, req)

		return err
	})
	if err != nil {
		log.Error("failed to fetch thread information from provider", slog.Any("error", err))

		return nil, err
	}

	return resp, nil
}

func (c *ThreadClient) Get(ctx context.Context, req *threadv1.GetThreadRequest) (*threadv1.Thread, error) {
	var (
		err  error
		resp *threadv1.Thread
	)

	err = c.rpc.Execute(ctx, func(tmc threadv1.ThreadManagementClient) error {
		resp, err = tmc.Get(ctx, req)

		return err
	})
	if err != nil {
		return nil, err
	}

	return resp, nil
}

func (c *ThreadClient) AddMember(ctx context.Context, req *threadv1.AddMemberRequest) (*threadv1.AddMemberResponse, error) {
	var (
		err  error
		resp *threadv1.AddMemberResponse
	)

	err = c.rpc.Execute(ctx, func(tmc threadv1.ThreadManagementClient) error {
		resp, err = tmc.AddMember(ctx, req)

		return err
	})
	if err != nil {
		return nil, err
	}

	return resp, nil
}

func (c *ThreadClient) RemoveMember(ctx context.Context, req *threadv1.RemoveMemberRequest) error {
	err := c.rpc.Execute(ctx, func(tmc threadv1.ThreadManagementClient) error {
		_, err := tmc.RemoveMember(ctx, req)

		return err
	})
	if err != nil {
		return err
	}

	return nil
}

func (c *ThreadClient) HandBackToBot(ctx context.Context, req *threadv1.HandBackToBotRequest) error {
	return c.rpc.Execute(ctx, func(tmc threadv1.ThreadManagementClient) error {
		_, err := tmc.HandBackToBot(ctx, req)

		return err
	})
}

func (c *ThreadClient) TakeOverFromBot(ctx context.Context, req *threadv1.TakeOverFromBotRequest) error {
	return c.rpc.Execute(ctx, func(tmc threadv1.ThreadManagementClient) error {
		_, err := tmc.TakeOverFromBot(ctx, req)

		return err
	})
}

func (c *ThreadClient) SetCrmContact(ctx context.Context, req *threadv1.SetCrmContactRequest) (*threadv1.SetCrmContactResponse, error) {
	var (
		err  error
		resp *threadv1.SetCrmContactResponse
	)

	err = c.rpc.Execute(ctx, func(tmc threadv1.ThreadManagementClient) error {
		resp, err = tmc.SetCrmContact(ctx, req)

		return err
	})
	if err != nil {
		return nil, err
	}

	return resp, nil
}

func (c *ThreadClient) Transfer(ctx context.Context, req *threadv1.TransferRequest) (*threadv1.TransferResponse, error) {
	var (
		err  error
		resp *threadv1.TransferResponse
	)

	err = c.rpc.Execute(ctx, func(tmc threadv1.ThreadManagementClient) error {
		resp, err = tmc.Transfer(ctx, req)

		return err
	})
	if err != nil {
		return nil, err
	}

	return resp, nil
}

func (c *ThreadClient) SetVariables(ctx context.Context, req *threadv1.SetVariablesRequest) (*threadv1.ThreadVariables, error) {
	var (
		err  error
		resp *threadv1.ThreadVariables
	)

	err = c.rpc.Execute(ctx, func(tmc threadv1.ThreadManagementClient) error {
		resp, err = tmc.SetVariables(ctx, req)

		return err
	})
	if err != nil {
		return nil, err
	}

	return resp, nil
}

func (c *ThreadClient) SearchVariables(ctx context.Context, req *threadv1.SearchVariablesRequest) (*threadv1.SearchVariablesResponse, error) {
	var (
		err  error
		resp *threadv1.SearchVariablesResponse
	)

	err = c.rpc.Execute(ctx, func(tmc threadv1.ThreadManagementClient) error {
		resp, err = tmc.SearchVariables(ctx, req)

		return err
	})
	if err != nil {
		return nil, err
	}

	return resp, nil
}

func (c *ThreadClient) LocateVariables(ctx context.Context, req *threadv1.LocateVariablesRequest) (*threadv1.ThreadVariables, error) {
	var (
		err  error
		resp *threadv1.ThreadVariables
	)

	err = c.rpc.Execute(ctx, func(tmc threadv1.ThreadManagementClient) error {
		resp, err = tmc.LocateVariables(ctx, req)

		return err
	})
	if err != nil {
		return nil, err
	}

	return resp, nil
}

func (c *ThreadClient) FlushVariables(ctx context.Context, req *threadv1.FlushVariablesRequest) (*threadv1.ThreadVariables, error) {
	var (
		err  error
		resp *threadv1.ThreadVariables
	)

	err = c.rpc.Execute(ctx, func(tmc threadv1.ThreadManagementClient) error {
		resp, err = tmc.FlushVariables(ctx, req)

		return err
	})
	if err != nil {
		return nil, err
	}

	return resp, nil
}

// MergeContactThreads hands over thread membership of the guest (source) contact
// to the authenticated (target) contact it was linked to. Idempotent.
func (c *ThreadClient) MergeContactThreads(ctx context.Context, req *threadv1.MergeContactThreadsRequest) (*threadv1.MergeContactThreadsResponse, error) {
	var (
		err  error
		resp *threadv1.MergeContactThreadsResponse
	)

	err = c.rpc.Execute(ctx, func(tmc threadv1.ThreadManagementClient) error {
		resp, err = tmc.MergeContactThreads(ctx, req)

		return err
	})
	if err != nil {
		c.logger.Error("failed to merge contact threads", slog.Any("error", err),
			slog.Int("domain_id", int(req.GetDomainId())),
			slog.String("source_contact_id", req.GetSourceContactId()),
			slog.String("target_contact_id", req.GetTargetContactId()))

		return nil, err
	}

	return resp, nil
}

func (c *ThreadClient) Create(ctx context.Context, req *threadv1.ThreadManagementCreateRequest) (*threadv1.ThreadManagementCreateResponse, error) {
	var response *threadv1.ThreadManagementCreateResponse

	err := c.rpc.Execute(ctx, func(tmc threadv1.ThreadManagementClient) error {
		var err error
		if response, err = tmc.Create(ctx, req); err != nil {
			return err
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	return response, nil
}

func (c *ThreadClient) Close() error {
	if c.rpc != nil {
		return c.rpc.Close()
	}

	return nil
}
