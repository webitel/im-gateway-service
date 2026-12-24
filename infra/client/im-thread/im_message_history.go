package imthread

import (
	"context"
	"fmt"
	"log/slog"

	"google.golang.org/grpc"

	"github.com/webitel/webitel-go-kit/infra/discovery"
	rpc "github.com/webitel/webitel-go-kit/infra/transport/gRPC"

	api "github.com/webitel/im-gateway-service/gen/go/gateway/v1"
	threadv1 "github.com/webitel/im-gateway-service/gen/go/thread/v1"
	webitel "github.com/webitel/im-gateway-service/infra/client"
	infratls "github.com/webitel/im-gateway-service/infra/tls"
	"github.com/webitel/im-gateway-service/internal/handler/grpc/mapper"
	"github.com/webitel/im-gateway-service/internal/service/dto"
)

type (
	MessageHistoryClient struct {
		logger *slog.Logger

		rpc *rpc.Client[threadv1.MessageHistoryClient]
	}
)

// NewMessageHistoryClient initializes a resilient gRPC client for the Message History service.
//
// Args:
//   - logger: logger for the client
//   - discovery: discovery provider for the Message History service
//   - tls: TLS configuration for the gRPC connection
//
// Returns:
//   - *MessageHistoryClient: a new instance of the MessageHistoryClient
//   - error: any error encountered during initialization
func NewMessageHistoryClient(logger *slog.Logger, discovery discovery.DiscoveryProvider, tls *infratls.Config) (*MessageHistoryClient, error) {
	log := logger.With(slog.String("component", "im-message-history-client"))

	factory := func(conn *grpc.ClientConn) threadv1.MessageHistoryClient {
		return threadv1.NewMessageHistoryClient(conn)
	}

	c, err := webitel.New(logger, discovery, ServiceName, tls, factory)
	if err != nil {
		log.Error("initialization failed", slog.Any("error", err))

		return nil, fmt.Errorf("[im-message-history-client] initialization failed: %w", err)
	}

	return &MessageHistoryClient{logger: log, rpc: c}, err
}

// toSearchMessageHistoryRequest builds the im-thread history request from the search query.
//
// Args:
//   - searchQuery: search query for the message history
//
// Returns:
//   - *threadv1.SearchMessageHistoryRequest: request for im-thread
func toSearchMessageHistoryRequest(searchQuery *dto.SearchMessageHistoryRequest) *threadv1.SearchMessageHistoryRequest {
	var cursor *threadv1.HistoryMessageCursorRequest
	if searchQuery.Cursor != nil {
		cursor = &threadv1.HistoryMessageCursorRequest{
			Id:     searchQuery.Cursor.ID,
			Before: searchQuery.Cursor.Before,
			Around: searchQuery.Cursor.Around,
		}
	}

	req := &threadv1.SearchMessageHistoryRequest{
		Fields:                 searchQuery.Fields,
		Ids:                    searchQuery.IDs,
		ThreadId:               searchQuery.ThreadIDs[0],
		SenderIds:              searchQuery.SenderIDs,
		Types:                  searchQuery.Types,
		DomainId:               searchQuery.DomainID,
		Cursor:                 cursor,
		Size:                   searchQuery.Size,
		CallerId:               searchQuery.CallerID,
		SystemMessageAllowList: toSystemMessageAllowList(searchQuery.SystemMessageAllowList),
		ConversationId:         searchQuery.ConversationID,
	}

	if searchQuery.SystemCall {
		systemCall := true
		req.SystemCall = &systemCall
	}

	return req
}

// Search performs a search for messages in the message history given a search query.
//
// Args:
//   - ctx: context of the request
//   - searchQuery: search query for the message history
//
// Returns:
//   - *dto.SearchMessageHistoryResponse: search result
//   - error: any error encountered during the search operation
func (c *MessageHistoryClient) Search(ctx context.Context, searchQuery *dto.SearchMessageHistoryRequest) (*dto.SearchMessageHistoryResponse, []*threadv1.ThreadMember, error) {
	log := c.logger.With(
		slog.Int("domain_id", int(searchQuery.DomainID)),
		slog.Uint64("size", uint64(searchQuery.Size)),
		slog.Any("thread_ids", searchQuery.ThreadIDs),
		slog.Any("cursor", searchQuery.Cursor),
	)

	req := toSearchMessageHistoryRequest(searchQuery)

	var (
		response *threadv1.SearchMessageHistoryResponse
		err      error
	)

	err = c.rpc.Execute(ctx, func(mhc threadv1.MessageHistoryClient) error {
		response, err = mhc.SearchThreadMessagesHistory(ctx, req)

		return err
	})
	if err != nil {
		log.Error("failed to search message history",
			slog.Any("error", err),
			slog.Any("request", searchQuery),
		)

		return nil, nil, err
	}

	respDto := ToSearchHistoryResponseDTO(response)

	return respDto, response.GetFrom(), nil
}

// SearchMessages performs a full-text search over message bodies, either
// within a single thread or across every thread the caller belongs to.
//
// Args:
//   - ctx: context of the request
//   - query: search query carrying the term, filters and the caller identity
//
// Returns:
//   - *dto.SearchMessageHistoryResponse: matched messages
//   - []*threadv1.ThreadMember: internal participants used for sender enrichment
//   - error: any error encountered during the search operation
func (c *MessageHistoryClient) SearchMessages(ctx context.Context, query *dto.SearchMessagesRequest) (*dto.SearchMessageHistoryResponse, []*threadv1.ThreadMember, error) {
	log := c.logger.With(
		slog.Int("domain_id", int(query.DomainID)),
		slog.Uint64("size", uint64(query.Size)),
		slog.String("thread_id", query.ThreadID),
		slog.Any("cursor", query.Cursor),
	)

	var cursor *threadv1.HistoryMessageCursorRequest
	if query.Cursor != nil {
		cursor = &threadv1.HistoryMessageCursorRequest{
			Id:     query.Cursor.ID,
			Before: query.Cursor.Before,
			Around: query.Cursor.Around,
		}
	}

	req := &threadv1.SearchMessagesRequest{
		Fields:                 query.Fields,
		Q:                      query.Term,
		ThreadId:               query.ThreadID,
		SenderIds:              query.SenderIDs,
		Types:                  query.Types,
		DomainId:               query.DomainID,
		CallerId:               query.CallerID,
		Cursor:                 cursor,
		Size:                   query.Size,
		SystemMessageAllowList: toSystemMessageAllowList(query.SystemMessageAllowList),
	}

	var (
		response *threadv1.SearchMessageHistoryResponse
		err      error
	)

	err = c.rpc.Execute(ctx, func(mhc threadv1.MessageHistoryClient) error {
		response, err = mhc.SearchMessages(ctx, req)

		return err
	})
	if err != nil {
		log.Error("failed to search messages", slog.Any("error", err))

		return nil, nil, err
	}

	return ToSearchHistoryResponseDTO(response), response.GetFrom(), nil
}

// SearchLeftThreads retrieves message history covering the user's closed
// membership periods within a threadv1.
//
// Args:
//   - ctx: context of the request
//   - query: search query for the left-threads message history
//
// Returns:
//   - *dto.SearchMessageHistoryResponse: flat search result
//   - []*threadv1.ThreadMember: internal participants used for sender enrichment
//   - error: any error encountered during the search operation
func (c *MessageHistoryClient) SearchLeftThreads(ctx context.Context, query *dto.SearchLeftThreadsMessageHistoryRequest) (*dto.SearchMessageHistoryResponse, []*threadv1.ThreadMember, error) {
	log := c.logger.With(
		slog.Int("domain_id", int(query.DomainID)),
		slog.Uint64("size", uint64(query.Size)),
		slog.String("thread_id", query.ThreadID),
		slog.Any("cursor", query.Cursor),
	)

	var cursor *threadv1.HistoryMessageCursorRequest
	if query.Cursor != nil {
		cursor = &threadv1.HistoryMessageCursorRequest{
			Id:     query.Cursor.ID,
			Before: query.Cursor.Before,
			Around: query.Cursor.Around,
		}
	}

	req := &threadv1.SearchLeftThreadsMessageHistoryRequest{
		Fields:                 query.Fields,
		ThreadId:               query.ThreadID,
		DomainId:               query.DomainID,
		CallerId:               query.CallerID,
		SenderIds:              query.SenderIDs,
		Types:                  query.Types,
		PeriodFrom:             query.PeriodFrom,
		PeriodTo:               query.PeriodTo,
		Cursor:                 cursor,
		Size:                   query.Size,
		SystemMessageAllowList: toSystemMessageAllowList(query.SystemMessageAllowList),
	}

	var (
		response *threadv1.SearchMessageHistoryResponse
		err      error
	)

	err = c.rpc.Execute(ctx, func(mhc threadv1.MessageHistoryClient) error {
		response, err = mhc.SearchLeftThreadsMessageHistory(ctx, req)

		return err
	})
	if err != nil {
		log.Error("failed to search left threads message history",
			slog.Any("error", err),
			slog.Any("request", query),
		)

		return nil, nil, err
	}

	return ToSearchHistoryResponseDTO(response), response.GetFrom(), nil
}

// GetRevisions fetches the edit and deletion history of a single message.
//
// Args:
//   - ctx: context of the request
//   - query: message id plus the caller im-thread-service authorizes against
//
// Returns:
//   - []*dto.MessageRevision: the message's revisions, oldest first
//   - error: any error encountered during the call
func (c *MessageHistoryClient) GetRevisions(ctx context.Context, query *dto.GetMessageRevisionsRequest) ([]*dto.MessageRevision, error) {
	log := c.logger.With(
		slog.Int("domain_id", int(query.DomainID)),
		slog.String("message_id", query.MessageID),
	)

	req := &threadv1.GetMessageRevisionsRequest{
		MessageId: query.MessageID,
		DomainId:  query.DomainID,
		CallerId:  query.CallerID,
	}

	var (
		response *threadv1.GetMessageRevisionsResponse
		err      error
	)

	err = c.rpc.Execute(ctx, func(mhc threadv1.MessageHistoryClient) error {
		response, err = mhc.GetMessageRevisions(ctx, req)

		return err
	})
	if err != nil {
		log.Error("failed to fetch message revisions", slog.Any("error", err))

		return nil, err
	}

	return MapRevisions(response.GetItems()), nil
}

// Close gracefully shuts down the underlying gRPC connection pool.
// If the client is nil, the method does nothing and returns nil.
//
// Returns:
//   - error: any error encountered during shutdown
func (c *MessageHistoryClient) CheckFileAccess(ctx context.Context, in *threadv1.CheckFileAccessRequest) (*threadv1.CheckFileAccessResponse, error) {
	var resp *threadv1.CheckFileAccessResponse

	err := c.rpc.Execute(ctx, func(mhc threadv1.MessageHistoryClient) error {
		var err error

		resp, err = mhc.CheckFileAccess(ctx, in)

		return err
	})

	return resp, err
}

func (c *MessageHistoryClient) Close() error {
	if c.rpc != nil {
		return c.rpc.Close()
	}

	return nil
}

// ToSearchHistoryResponseDTO maps a SearchMessageHistoryResponse to a SearchMessageHistoryResponseDTO.
//
// Args:
//   - resp: The SearchMessageHistoryResponse to be mapped.
//
// Returns:
//   - A SearchMessageHistoryResponseDTO with the given messages, next cursor, next, from, and paging.
func ToSearchHistoryResponseDTO(resp *threadv1.SearchMessageHistoryResponse) *dto.SearchMessageHistoryResponse {
	if resp == nil {
		return &dto.SearchMessageHistoryResponse{}
	}

	return &dto.SearchMessageHistoryResponse{
		Messages:      mapMessages(resp.GetItems()),
		NextCursor:    mapCursor(resp.GetNextCursor()),
		PrevCursor:    mapCursor(resp.GetPrevCursor()),
		UpdatesCursor: resp.GetUpdatesCursor(),
	}
}

// mapMessages maps a slice of HistoryMessageDTOs to a slice of HistoryMessages.
//
// Args:
//   - pbMsgs: The slice of HistoryMessageDTOs to be mapped.
//
// Returns:
//   - A slice of HistoryMessages with the given IDs, thread IDs, sender IDs, receiver IDs, types, bodies, metadata, created at times, updated at times, documents, and images.
func mapMessages(pbMsgs []*threadv1.HistoryMessage) []*dto.HistoryMessage {
	if len(pbMsgs) == 0 {
		return make([]*dto.HistoryMessage, 0)
	}

	res := make([]*dto.HistoryMessage, len(pbMsgs))
	for i, m := range pbMsgs {
		res[i] = &dto.HistoryMessage{
			ID:              m.GetId(),
			ThreadID:        m.GetThreadId(),
			SenderID:        m.GetSenderId(),
			Type:            m.GetType(),
			Body:            m.GetBody(),
			Metadata:        m.GetMetadata().AsMap(),
			CreatedAt:       m.GetCreatedAt(),
			UpdatedAt:       m.GetUpdatedAt(),
			Seq:             m.GetSeq(),
			Documents:       mapDocuments(m.GetDocuments()),
			Images:          mapImages(m.GetImages()),
			Location:        MapLocation(m.GetLocation()),
			Contact:         MapContact(m.GetContact()),
			Interactive:     MapInteractive(m.GetInteractive()),
			System:          MapSystem(m.GetSystem()),
			ReactedMetadata: MapInteractiveCallback(m.GetReactedMetadata()),
			ReplyTo:         MapReplyTo(m.GetReplyTo()),
			ForwardOrigin:   MapForwardOrigin(m.GetForwardOrigin()),
			Reactions:       MapReactions(m.GetReactions()),
			Deleted:         m.GetDeleted(),
			DeletedAt:       m.GetDeletedAt(),
			DeletedBy:       mapThreadMember(m.GetDeletedBy()),
			RevisionCount:   m.GetRevisionCount(),
			Failures:        mapDeliveryFailures(m.GetFailures()),
			ConversationID:  m.GetConversationId(),
			OriginThreadID:  m.GetOriginThreadId(),
		}
	}

	return res
}

func mapDeliveryFailures(failures []*threadv1.DeliveryFailure) []*dto.MessageFailure {
	if len(failures) == 0 {
		return nil
	}

	res := make([]*dto.MessageFailure, 0, len(failures))
	for _, f := range failures {
		res = append(res, &dto.MessageFailure{
			MemberID:     f.GetMemberId(),
			ErrorCode:    f.GetError().GetCode(),
			ErrorMessage: f.GetError().GetMessage(),
		})
	}

	return res
}

// MapRevisions maps the change history of a single message onto its DTO form,
// preserving the oldest-first order im-thread-service returns.
func MapRevisions(revisions []*threadv1.MessageRevision) []*dto.MessageRevision {
	if len(revisions) == 0 {
		return make([]*dto.MessageRevision, 0)
	}

	res := make([]*dto.MessageRevision, 0, len(revisions))
	for _, r := range revisions {
		res = append(res, &dto.MessageRevision{
			Version:   r.GetVersion(),
			Action:    api.MessageRevisionAction(r.GetAction()),
			Body:      r.GetBody(),
			ChangedBy: mapThreadMember(r.GetChangedBy()),
			ChangedAt: r.GetChangedAt(),
		})
	}

	return res
}

func mapThreadMember(member *threadv1.ThreadMember) *dto.MessageSender {
	if member == nil {
		return nil
	}

	return &dto.MessageSender{
		ContactID: member.GetContactId(),
		MemberID:  member.GetId(),
		Role:      int(member.GetRole()),
	}
}

func MapReplyTo(replyTo *threadv1.ReplyToMessage) *dto.HistoryReplyTo {
	if replyTo == nil {
		return nil
	}

	return &dto.HistoryReplyTo{
		MessageID:      replyTo.GetMessageId(),
		SenderID:       replyTo.GetSenderId(),
		Type:           replyTo.GetType(),
		Body:           replyTo.GetBody(),
		CreatedAt:      replyTo.GetCreatedAt(),
		AttachmentKind: replyTo.AttachmentKind,
		AttachmentName: replyTo.AttachmentName,
		AttachmentMime: replyTo.AttachmentMime,

		AttachmentAddress: replyTo.AttachmentAddress,
		IsDeleted:         replyTo.GetIsDeleted(),
	}
}

func MapForwardOrigin(origin *threadv1.ForwardOrigin) *api.ForwardOrigin {
	if origin == nil {
		return nil
	}

	return &api.ForwardOrigin{
		Kind:            api.ForwardOriginKind(origin.GetKind()),
		SenderId:        origin.GetSenderId(),
		SenderName:      origin.GetSenderName(),
		OriginalSentAt:  origin.GetOriginalSentAt(),
		SourceMessageId: origin.GetSourceMessageId(),
	}
}

// MapReactions converts the thread-service emoji reaction aggregates to the
// gateway shape, flattening ReactionContent to a plain emoji string.
func MapReactions(reactions []*threadv1.MessageReaction) []*api.MessageReaction {
	if len(reactions) == 0 {
		return nil
	}

	res := make([]*api.MessageReaction, 0, len(reactions))
	for _, r := range reactions {
		if r == nil {
			continue
		}

		res = append(res, &api.MessageReaction{
			Emoji:         r.GetReaction().GetEmoji(),
			Count:         r.GetCount(),
			ReactedByMe:   r.GetReactedByMe(),
			ReactorIds:    r.GetReactorIds(),
			LastReactedAt: r.GetLastReactedAt(),
		})
	}

	return res
}

func MapInteractiveCallback(callback *threadv1.InteractiveCallback) *dto.APIInteractiveCallbackWrapper {
	if callback == nil {
		return nil
	}

	return &dto.APIInteractiveCallbackWrapper{
		InteractiveCallback: &api.InteractiveCallback{
			ReactedBy:    &api.ThreadMember{},
			InReplyTo:    callback.GetInReplyTo(),
			ButtonCode:   callback.GetButtonCode(),
			CallbackData: callback.GetCallbackData(),
			ReactedAt:    callback.GetReactedAt(),
		},
		ContactID: callback.GetReactedBy(),
	}
}

func MapSystem(system *threadv1.System) *api.System {
	if system == nil {
		return nil
	}

	return &api.System{
		Type:      system.GetType(),
		Metadata:  system.GetMetadata(),
		MessageId: system.GetMessageId(),
	}
}

func MapInteractive(interactive *threadv1.Interactive) *api.Interactive {
	if interactive == nil {
		return nil
	}

	converted, _ := mapper.Convert(interactive, new(api.Interactive))

	return converted
}

func MapLocation(location *threadv1.Location) *api.MessageLocation {
	if location == nil {
		return nil
	}

	return &api.MessageLocation{
		Longitude: location.GetLongitude(),
		Latitude:  location.GetLatitude(),
		Address:   location.Address,
		Name:      location.Name,
	}
}

func MapContact(contact *threadv1.Contact) *api.MessageContact {
	if contact == nil {
		return nil
	}

	return &api.MessageContact{
		Name:  contact.Name,
		Email: contact.Email,
		Phone: contact.PhoneNumber,
	}
}

// mapDocuments maps a slice of DocumentDTOs to a slice of HistoryDocuments.
//
// Args:
//   - pbDocs: The slice of DocumentDTOs to be mapped.
//
// Returns:
//   - A slice of HistoryDocuments with the given IDs, message IDs, file IDs, names, mime types, sizes, created at times, and URLs.
func mapDocuments(pbDocs []*threadv1.Document) []dto.HistoryDocument {
	res := make([]dto.HistoryDocument, len(pbDocs))
	for i, d := range pbDocs {
		res[i] = dto.HistoryDocument{
			ID:        d.GetId(),
			MessageID: d.GetMessageId(),
			FileID:    d.GetFileId(),
			Name:      d.GetName(),
			Mime:      d.GetMime(),
			Size:      d.GetSize(),
			CreatedAt: d.GetCreatedAt(),
			URL:       d.GetUrl(),
		}
	}

	return res
}

// mapImages maps a slice of ImageDTOs to a slice of HistoryImages.
//
// Args:
//   - pbImgs: The slice of ImageDTOs to be mapped.
//
// Returns:
//   - A slice of HistoryImages with the given IDs, message IDs, file IDs, mime types, widths, heights, created at times, and URLs.
func mapImages(pbImgs []*threadv1.Image) []dto.HistoryImage {
	res := make([]dto.HistoryImage, len(pbImgs))
	for i, img := range pbImgs {
		res[i] = dto.HistoryImage{
			ID:        img.GetId(),
			MessageID: img.GetMessageId(),
			FileID:    img.GetFileId(),
			Mime:      img.GetMime(),
			Width:     img.GetWidth(),
			Height:    img.GetHeight(),
			CreatedAt: img.GetCreatedAt(),
			URL:       img.GetUrl(),
		}
	}

	return res
}

// mapCursor maps a HistoryMessageCursor from threadv1 to a HistoryMessageCursor from dto.
//
// Args:
//   - c: The HistoryMessageCursor to be mapped.
//
// Returns:
//   - A HistoryMessageCursor with the given created at time, ID, and direction. If c is nil, returns nil.
func mapCursor(c *threadv1.HistoryMessageCursorResponse) *dto.HistoryMessageCursor {
	if c == nil {
		return nil
	}

	return &dto.HistoryMessageCursor{
		ID: c.GetId(),
	}
}

func toSystemMessageAllowList(a *dto.SystemMessageAllowList) *threadv1.SystemMessageAllowList {
	if a == nil {
		return nil
	}

	return &threadv1.SystemMessageAllowList{Types: a.Types}
}
