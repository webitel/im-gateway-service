package service

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/hashicorp/golang-lru/v2/expirable"
	"golang.org/x/sync/singleflight"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	adminv1 "github.com/webitel/im-gateway-service/gen/go/admin/v1"
	"github.com/webitel/im-gateway-service/gen/go/contact/v1"
	gtwthread "github.com/webitel/im-gateway-service/gen/go/gateway/v1"
	providerv1 "github.com/webitel/im-gateway-service/gen/go/provider/v1"
	threadv1 "github.com/webitel/im-gateway-service/gen/go/thread/v1"
)

const (
	// [SUCCESS_CACHE_TTL] Gate / app renames must reach the right panel within this window.
	channelCacheTTL = 60 * time.Second
	// [FAILURE_CACHE_TTL] Transient lookup failures are retried soon.
	channelFailureCacheTTL = 5 * time.Second
	// [NOT_FOUND_CACHE_TTL] A deleted gate / app is a stable negative.
	channelNotFoundCacheTTL = 5 * time.Minute
	// [LOOKUP_TIMEOUT] Bounds the lookup so a slow backend only makes the channel partial, never drops the thread.
	channelLookupTimeout = 500 * time.Millisecond
	// [CACHE_SIZE] Distinct gates / apps across domains -- expected to be small.
	channelCacheSize = 1024
)

// ThreadChannelResolver resolves the channel a thread came in through.
type ThreadChannelResolver interface {
	// Resolve returns nil only when the thread has no known channel source; a failed
	// lookup yields a partial channel: the id plus what im-thread stores about the gate.
	Resolve(ctx context.Context, domainID int64, thr *threadv1.Thread, contacts map[string]*contact.Contact) *gtwthread.ThreadChannel
	// AttachCapabilities sets the message capabilities of every member contact
	// of dst, the gateway form of thr. Contacts whose channel cannot be
	// resolved are left without them.
	AttachCapabilities(ctx context.Context, domainID int64, thr *threadv1.Thread, contacts map[string]*contact.Contact, dst *gtwthread.Thread)
}

// GateGetter is the slice of the im-providers gate client the resolver needs.
type GateGetter interface {
	GetGate(ctx context.Context, in *providerv1.GetGateRequest, opts ...grpc.CallOption) (*providerv1.GetGateResponse, error)
}

// ThreadChannelService resolves thread channels from im-providers gates and
// im-account applications, caching both.
type ThreadChannelService struct {
	gates  GateGetter
	apps   AdminAppSearcher
	cache  *channelCache
	logger *slog.Logger
}

var _ ThreadChannelResolver = (*ThreadChannelService)(nil)

func NewThreadChannelService(gates GateGetter, apps AdminAppSearcher, logger *slog.Logger) *ThreadChannelService {
	return &ThreadChannelService{
		gates:  gates,
		apps:   apps,
		cache:  newChannelCache(),
		logger: logger.With("component", "thread_channel_service"),
	}
}

func (s *ThreadChannelService) Resolve(ctx context.Context, domainID int64, thr *threadv1.Thread, contacts map[string]*contact.Contact) *gtwthread.ThreadChannel {
	src := channelSourceOf(thr, contacts)

	switch {
	case src.gateID != "":
		ch := s.gate(ctx, domainID, src.gateID).threadChannel()
		if ch == nil {
			return storedGateChannel(src.gateID, thr.GetSource())
		}

		return withSourceName(ch, thr.GetSource())
	case src.appID != "":
		ch := s.cache.get(ctx, "app:"+cacheKey(domainID, src.appID), func(ctx context.Context) (*resolvedChannel, error) {
			return s.appChannel(ctx, domainID, src.appID)
		}).threadChannel()
		if ch == nil {
			// Portal or widget is unknown without the application, so the type stays unspecified.
			return &gtwthread.ThreadChannel{Id: src.appID}
		}

		return ch
	default:
		return nil
	}
}

func (s *ThreadChannelService) AttachCapabilities(ctx context.Context, domainID int64, thr *threadv1.Thread, contacts map[string]*contact.Contact, dst *gtwthread.Thread) {
	gates := make(map[string]string, len(thr.GetMembers()))

	for _, m := range thr.GetMembers() {
		if c := contacts[m.GetContactId()]; c != nil {
			gates[m.GetId()] = memberGateID(thr, m, c)
		}
	}

	for _, m := range dst.GetMembers() {
		gateID, ok := gates[m.GetId()]
		if !ok {
			continue
		}

		if gateID == "" {
			m.Contact.Capabilities = nativeMessageCapabilities()

			continue
		}

		m.Contact.Capabilities = s.gate(ctx, domainID, gateID).messageCapabilities()
	}
}

// memberGateID returns the gate the member reads the thread through, or "" when
// the member reads it in Webitel itself. Operators and bots always do, even if
// their row carries the thread's gate. An external member whose own row lost the
// gate is served by the gate of the thread, as im-thread delivers to it.
func memberGateID(thr *threadv1.Thread, m *threadv1.ThreadMember, c *contact.Contact) string {
	if m.GetIsBot() || c.GetIsBot() || c.GetIssId() == WebitelIssuer {
		return ""
	}

	if m.GetVia() != "" {
		return m.GetVia()
	}

	return channelSourceOf(thr, nil).gateID
}

// nativeMessageCapabilities are the operations of clients that read the thread
// through the Webitel API: they receive replies, edits and deletions as is.
func nativeMessageCapabilities() *gtwthread.MessageCapabilities {
	return &gtwthread.MessageCapabilities{Reply: true, Edit: true, Delete: true}
}

func (s *ThreadChannelService) gate(ctx context.Context, domainID int64, gateID string) *resolvedChannel {
	return s.cache.get(ctx, "gate:"+cacheKey(domainID, gateID), func(ctx context.Context) (*resolvedChannel, error) {
		return s.gateChannel(ctx, domainID, gateID)
	})
}

func (s *ThreadChannelService) gateChannel(ctx context.Context, domainID int64, gateID string) (*resolvedChannel, error) {
	res, err := s.gates.GetGate(ctx, &providerv1.GetGateRequest{Id: gateID, DomainId: domainID})
	if err != nil {
		s.logger.WarnContext(ctx, "THREAD_CHANNEL_GATE_LOOKUP_FAILED", slog.Int64("domain_id", domainID), slog.String("gate_id", gateID), slog.Any("err", err))

		return nil, err
	}

	gate := res.GetItem()

	return &resolvedChannel{
		channel: &gtwthread.ThreadChannel{
			Type:    gateChannelType(gate.GetType()),
			Name:    gate.GetName(),
			Address: gate.GetAddress(),
			Id:      gate.GetId(),
		},
		capabilities: &gtwthread.MessageCapabilities{
			Reply:  gate.GetCapabilities().GetReply(),
			Edit:   gate.GetCapabilities().GetEdit(),
			Delete: gate.GetCapabilities().GetDelete(),
		},
	}, nil
}

func (s *ThreadChannelService) appChannel(ctx context.Context, domainID int64, appID string) (*resolvedChannel, error) {
	res, err := s.apps.SearchApps(ctx, &adminv1.SearchAppRequest{
		Dc:     domainID,
		Id:     appID,
		Fields: []string{"id", "name", "type"},
	})
	if err != nil {
		s.logger.WarnContext(ctx, "THREAD_CHANNEL_APP_LOOKUP_FAILED", slog.Int64("domain_id", domainID), slog.String("app_id", appID), slog.Any("err", err))

		return nil, err
	}

	for _, app := range res.GetData() {
		if app.GetId() != appID {
			continue
		}

		return &resolvedChannel{channel: &gtwthread.ThreadChannel{
			Type: appChannelType(app.GetType()),
			Name: app.GetName(),
			Id:   app.GetId(),
		}}, nil
	}

	return nil, status.Error(codes.NotFound, "application not found")
}

// storedGateChannel builds the channel of a gate whose lookup failed.
func storedGateChannel(gateID string, src *threadv1.ThreadSource) *gtwthread.ThreadChannel {
	return &gtwthread.ThreadChannel{Id: gateID, Name: src.GetName(), Type: storedGateChannelType(src.GetType())}
}

// withSourceName shows the gate name im-thread stores for the thread, so the
// displayed channel name is the one Search sorts by ("channel_name"). The live
// gate name is kept only while im-thread has none yet. ch is the caller's own
// copy (see channelCache.get), so it is safe to modify.
func withSourceName(ch *gtwthread.ThreadChannel, src *threadv1.ThreadSource) *gtwthread.ThreadChannel {
	if ch != nil && src.GetName() != "" && src.GetId() == ch.GetId() {
		ch.Name = src.GetName()
	}

	return ch
}

// channelSource identifies where a thread came from: the gate an external
// member reaches it through, or the application a portal client signed in via.
type channelSource struct {
	gateID string
	appID  string
}

// channelSourceOf picks the thread's channel source. The gate im-thread
// reports as the thread source wins, so the channel matches what Search sorts
// by. Otherwise a human member behind a gate; a bot-only gate is the fallback;
// otherwise the application of the first non-operator human member is used.
// Operators (webitel issuer) carry the operator app and never define the channel.
func channelSourceOf(thr *threadv1.Thread, contacts map[string]*contact.Contact) channelSource {
	if gateID := thr.GetSource().GetId(); gateID != "" {
		return channelSource{gateID: gateID}
	}

	var botGate string

	for _, m := range thr.GetMembers() {
		if m.GetVia() == "" {
			continue
		}

		if !m.GetIsBot() {
			return channelSource{gateID: m.GetVia()}
		}

		if botGate == "" {
			botGate = m.GetVia()
		}
	}

	if botGate != "" {
		return channelSource{gateID: botGate}
	}

	for _, m := range thr.GetMembers() {
		if m.GetIsBot() {
			continue
		}

		c := contacts[m.GetContactId()]
		if c == nil || c.GetIsBot() || c.GetIssId() == WebitelIssuer || c.GetAppId() == "" {
			continue
		}

		return channelSource{appID: c.GetAppId()}
	}

	return channelSource{}
}

// gateChannelTypes maps the provider types that have a channel logo; any other
// provider type (META_APP) is reported as unspecified.
var gateChannelTypes = map[providerv1.ProviderType]gtwthread.ThreadChannelType{
	providerv1.ProviderType_PROVIDER_TYPE_WHATSAPP:     gtwthread.ThreadChannelType_THREAD_CHANNEL_TYPE_WHATSAPP,
	providerv1.ProviderType_PROVIDER_TYPE_FACEBOOK:     gtwthread.ThreadChannelType_THREAD_CHANNEL_TYPE_FACEBOOK,
	providerv1.ProviderType_PROVIDER_TYPE_VIBER_BM:     gtwthread.ThreadChannelType_THREAD_CHANNEL_TYPE_VIBER_BM,
	providerv1.ProviderType_PROVIDER_TYPE_CUSTOM:       gtwthread.ThreadChannelType_THREAD_CHANNEL_TYPE_CUSTOM,
	providerv1.ProviderType_PROVIDER_TYPE_TELEGRAM_BOT: gtwthread.ThreadChannelType_THREAD_CHANNEL_TYPE_TELEGRAM_BOT,
	providerv1.ProviderType_PROVIDER_TYPE_TELEGRAM_APP: gtwthread.ThreadChannelType_THREAD_CHANNEL_TYPE_TELEGRAM_APP,
	providerv1.ProviderType_PROVIDER_TYPE_VIBER:        gtwthread.ThreadChannelType_THREAD_CHANNEL_TYPE_VIBER,
	providerv1.ProviderType_PROVIDER_TYPE_INSTAGRAM:    gtwthread.ThreadChannelType_THREAD_CHANNEL_TYPE_INSTAGRAM,
}

func gateChannelType(t providerv1.ProviderType) gtwthread.ThreadChannelType {
	return gateChannelTypes[t] // zero value: THREAD_CHANNEL_TYPE_UNSPECIFIED
}

// storedGateChannelType maps the provider type im-thread stores ("viber_bm"); unknown is unspecified.
func storedGateChannelType(t string) gtwthread.ThreadChannelType {
	return gateChannelType(providerv1.ProviderType(providerv1.ProviderType_value["PROVIDER_TYPE_"+strings.ToUpper(t)]))
}

func appChannelType(t adminv1.AppType) gtwthread.ThreadChannelType {
	if t == adminv1.AppType_APP_TYPE_WIDGET {
		return gtwthread.ThreadChannelType_THREAD_CHANNEL_TYPE_WIDGET
	}

	// Unspecified: applications created before the type existed are portals.
	return gtwthread.ThreadChannelType_THREAD_CHANNEL_TYPE_PORTAL
}

// resolvedChannel is a cached lookup result: the channel shown to the client and
// the message operations it supports.
type resolvedChannel struct {
	channel      *gtwthread.ThreadChannel
	capabilities *gtwthread.MessageCapabilities
}

func (r *resolvedChannel) clone() *resolvedChannel {
	if r == nil {
		return nil
	}

	return &resolvedChannel{
		channel:      proto.CloneOf(r.channel),
		capabilities: proto.CloneOf(r.capabilities),
	}
}

func (r *resolvedChannel) threadChannel() *gtwthread.ThreadChannel {
	if r == nil {
		return nil
	}

	return r.channel
}

func (r *resolvedChannel) messageCapabilities() *gtwthread.MessageCapabilities {
	if r == nil {
		return nil
	}

	return r.capabilities
}

// channelCache memoizes channel lookups with separate TTLs for hits, stable
// misses (not found) and transient failures, collapsing concurrent lookups of
// the same key into one RPC.
type channelCache struct {
	hits     *expirable.LRU[string, *resolvedChannel]
	notFound *expirable.LRU[string, struct{}]
	failures *expirable.LRU[string, struct{}]
	group    singleflight.Group
}

func newChannelCache() *channelCache {
	return &channelCache{
		hits:     expirable.NewLRU[string, *resolvedChannel](channelCacheSize, nil, channelCacheTTL),
		notFound: expirable.NewLRU[string, struct{}](channelCacheSize, nil, channelNotFoundCacheTTL),
		failures: expirable.NewLRU[string, struct{}](channelCacheSize, nil, channelFailureCacheTTL),
	}
}

// get returns the cached channel for key or runs lookup. A failed lookup
// yields nil. Each caller gets its own copy of the cached channel.
func (c *channelCache) get(ctx context.Context, key string, lookup func(context.Context) (*resolvedChannel, error)) *resolvedChannel {
	if ch, ok := c.hits.Get(key); ok {
		return ch.clone()
	}

	if c.notFound.Contains(key) || c.failures.Contains(key) {
		return nil
	}

	v, _, _ := c.group.Do(key, func() (any, error) {
		// Detach from the triggering caller (its cancellation and end-user
		// identity headers) and bound the shared lookup, as AppConfigService does.
		lookupCtx, cancel := context.WithTimeout(stripIdentityMetadata(context.WithoutCancel(ctx)), channelLookupTimeout)
		defer cancel()

		ch, err := lookup(lookupCtx)
		switch {
		case err == nil:
			c.hits.Add(key, ch)
		case status.Code(err) == codes.NotFound:
			c.notFound.Add(key, struct{}{})
		default:
			c.failures.Add(key, struct{}{})
		}

		return ch, nil
	})

	ch, ok := v.(*resolvedChannel)
	if !ok {
		return nil
	}

	return ch.clone()
}
