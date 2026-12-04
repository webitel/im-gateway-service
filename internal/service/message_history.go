package service

import (
	"context"
	"log/slog"
	"maps"
	"slices"

	"github.com/webitel/im-gateway-service/gen/go/contact/v1"
	api "github.com/webitel/im-gateway-service/gen/go/gateway/v1"
	threadv1 "github.com/webitel/im-gateway-service/gen/go/thread/v1"
	"github.com/webitel/im-gateway-service/infra/auth"
	imcontact "github.com/webitel/im-gateway-service/infra/client/im-contact"
	imthread "github.com/webitel/im-gateway-service/infra/client/im-thread"
	"github.com/webitel/im-gateway-service/internal/service/dto"
)

type (
	MessageHistorySearcher interface {
		Search(ctx context.Context, searchQuery *dto.SearchMessageHistoryRequest) (*dto.SearchMessageHistoryResponse, error)
		SearchMessages(ctx context.Context, query *dto.SearchMessagesRequest) (*dto.SearchMessageHistoryResponse, error)
		SearchLeftThreads(ctx context.Context, query *dto.SearchLeftThreadsMessageHistoryRequest) (*dto.SearchMessageHistoryResponse, error)
		GetRevisions(ctx context.Context, query *dto.GetMessageRevisionsRequest) ([]*dto.MessageRevision, error)
	}

	messageHistory struct {
		logger        *slog.Logger
		historyClient *imthread.MessageHistoryClient
		contactClient *imcontact.Client
		appConfig     AppConfigProvider
	}
)

// NewMessageHistory returns a new instance of MessageHistorySearcher.
//
// Args:
//   - logger: logger for the service
//   - historyClient: client for the Message History service
//   - contactClient: client for the Contact service
//   - appConfig: application configuration provider for system message policies
//
// Returns:
//   - A new instance of MessageHistorySearcher
func NewMessageHistory(logger *slog.Logger, historyClient *imthread.MessageHistoryClient, contactClient *imcontact.Client, appConfig AppConfigProvider) *messageHistory {
	return &messageHistory{
		logger:        logger,
		historyClient: historyClient,
		contactClient: contactClient,
		appConfig:     appConfig,
	}
}

// Search performs a search for messages in the message history given a search query.
//
// Args:
//   - ctx: context of the request
//   - searchQuery: search query for the message history
//
// Returns:
//   - response: search result
//   - error: any error encountered during the search operation
func (s *messageHistory) Search(ctx context.Context, searchQuery *dto.SearchMessageHistoryRequest) (*dto.SearchMessageHistoryResponse, error) {
	log := s.logger.With(
		slog.String("op", "messageHistory.Search"),
		slog.Any("threads", searchQuery.ThreadIDs),
	)

	identity, ok := auth.GetIdentityFromContext(ctx)
	if !ok {
		log.ErrorContext(ctx, "identity not found")

		return nil, auth.IdentityNotFoundErr
	}

	searchQuery.DomainID = int32(identity.GetDomainID())
	searchQuery.CallerID = identity.GetContactID()
	searchQuery.SystemCall = auth.HasPermission(ctx, auth.PermissionIMReadAll)
	// Fail open: with the application policy unknown, system messages are not filtered.
	if appPolicy, err := s.appConfig.ResolveAppPolicy(ctx, identity.GetDomainID(), identity.GetApplicationID()); err == nil {
		searchQuery.SystemMessageAllowList = appPolicy.SystemMessages.ToDTO()
	}

	response, fromInternal, err := s.historyClient.Search(ctx, searchQuery)
	if err != nil {
		log.Error("failed to fetch message history", slog.Any("err", err))

		return nil, err
	}

	identityMap, err := s.fetchParticipantMap(ctx, identity.GetIssuer(), searchQuery.DomainID, fromInternal, historyExtraContactIDs(response.Messages)...)
	if err != nil {
		log.Error("failed to fetch participants info", slog.Any("err", err))

		return nil, err
	}

	s.enrichResponse(response, fromInternal, identityMap)

	return response, nil
}

// SearchMessages performs a full-text search over message bodies. The caller
// is taken from the authenticated identity, so im-thread-service can restrict
// the result to the dialogs that identity is entitled to read.
//
// Args:
//   - ctx: context of the request
//   - query: search query carrying the term and optional filters
//
// Returns:
//   - response: matched messages, each carrying the thread it belongs to
//   - error: any error encountered during the search operation
func (s *messageHistory) SearchMessages(ctx context.Context, query *dto.SearchMessagesRequest) (*dto.SearchMessageHistoryResponse, error) {
	log := s.logger.With(
		slog.String("op", "messageHistory.SearchMessages"),
		slog.String("thread", query.ThreadID),
	)

	identity, ok := auth.GetIdentityFromContext(ctx)
	if !ok {
		log.ErrorContext(ctx, "identity not found")

		return nil, auth.IdentityNotFoundErr
	}

	query.DomainID = int32(identity.GetDomainID())
	query.CallerID = identity.GetContactID()
	// Fail open: with the application policy unknown, system messages are not filtered.
	if appPolicy, err := s.appConfig.ResolveAppPolicy(ctx, identity.GetDomainID(), identity.GetApplicationID()); err == nil {
		query.SystemMessageAllowList = appPolicy.SystemMessages.ToDTO()
	}

	response, fromInternal, err := s.historyClient.SearchMessages(ctx, query)
	if err != nil {
		log.Error("failed to search messages", slog.Any("err", err))

		return nil, err
	}

	quotedSenders := make([]string, 0)

	for _, m := range response.Messages {
		if m.ReplyTo != nil {
			quotedSenders = append(quotedSenders, m.ReplyTo.SenderID)
		}

		if m.DeletedBy != nil {
			quotedSenders = append(quotedSenders, m.DeletedBy.ContactID)
		}

		for _, f := range m.Failures {
			quotedSenders = append(quotedSenders, f.MemberID)
		}
	}

	identityMap, err := s.fetchParticipantMap(ctx, identity.GetIssuer(), query.DomainID, fromInternal, quotedSenders...)
	if err != nil {
		log.Error("failed to fetch participants info", slog.Any("err", err))

		return nil, err
	}

	s.enrichResponse(response, fromInternal, identityMap)

	return response, nil
}

// SearchLeftThreads performs a search for messages covering the user's closed
// membership periods within a thread.
//
// Args:
//   - ctx: context of the request
//   - query: search query for the left-threads message history
//
// Returns:
//   - response: flat search result with sender enrichment
//   - error: any error encountered during the search operation
func (s *messageHistory) SearchLeftThreads(ctx context.Context, query *dto.SearchLeftThreadsMessageHistoryRequest) (*dto.SearchMessageHistoryResponse, error) {
	log := s.logger.With(
		slog.String("op", "messageHistory.SearchLeftThreads"),
		slog.String("thread", query.ThreadID),
	)

	identity, ok := auth.GetIdentityFromContext(ctx)
	if !ok {
		log.ErrorContext(ctx, "identity not found")

		return nil, auth.IdentityNotFoundErr
	}

	query.DomainID = int32(identity.GetDomainID())
	query.CallerID = identity.GetContactID()
	// Fail open: with the application policy unknown, system messages are not filtered.
	if appPolicy, err := s.appConfig.ResolveAppPolicy(ctx, identity.GetDomainID(), identity.GetApplicationID()); err == nil {
		query.SystemMessageAllowList = appPolicy.SystemMessages.ToDTO()
	}

	response, fromInternal, err := s.historyClient.SearchLeftThreads(ctx, query)
	if err != nil {
		log.Error("failed to fetch left threads message history", slog.Any("err", err))

		return nil, err
	}

	quotedSenders := make([]string, 0)

	for _, m := range response.Messages {
		if m.ReplyTo != nil {
			quotedSenders = append(quotedSenders, m.ReplyTo.SenderID)
		}

		if m.DeletedBy != nil {
			quotedSenders = append(quotedSenders, m.DeletedBy.ContactID)
		}

		for _, f := range m.Failures {
			quotedSenders = append(quotedSenders, f.MemberID)
		}
	}

	identityMap, err := s.fetchParticipantMap(ctx, identity.GetIssuer(), query.DomainID, fromInternal, quotedSenders...)
	if err != nil {
		log.Error("failed to fetch participants info", slog.Any("err", err))

		return nil, err
	}

	s.enrichResponse(response, fromInternal, identityMap)

	return response, nil
}

// GetRevisions returns the edit and deletion history of a single message.
// Membership is enforced by im-thread-service, which sees the caller through
// the caller id set here.
//
// Args:
//   - ctx: context of the request
//   - query: message id to read the history of
//
// Returns:
//   - []*dto.MessageRevision: the message's revisions, oldest first
//   - error: any error encountered during the call
func (s *messageHistory) GetRevisions(ctx context.Context, query *dto.GetMessageRevisionsRequest) ([]*dto.MessageRevision, error) {
	log := s.logger.With(
		slog.String("op", "messageHistory.GetRevisions"),
		slog.String("message", query.MessageID),
	)

	identity, ok := auth.GetIdentityFromContext(ctx)
	if !ok {
		log.ErrorContext(ctx, "identity not found")

		return nil, auth.IdentityNotFoundErr
	}

	query.DomainID = int32(identity.GetDomainID())
	query.CallerID = identity.GetContactID()

	revisions, err := s.historyClient.GetRevisions(ctx, query)
	if err != nil {
		log.Error("failed to fetch message revisions", slog.Any("err", err))

		return nil, err
	}

	changers := make([]string, 0, len(revisions))
	for _, r := range revisions {
		if r.ChangedBy != nil {
			changers = append(changers, r.ChangedBy.ContactID)
		}
	}

	identityMap, err := s.fetchParticipantMap(ctx, identity.GetIssuer(), query.DomainID, nil, changers...)
	if err != nil {
		log.Error("failed to fetch changers info", slog.Any("err", err))

		return nil, err
	}

	for _, r := range revisions {
		enrichContact(r.ChangedBy, identityMap)
	}

	return revisions, nil
}

// historyExtraContactIDs are the non-sender contacts history messages reference.
func historyExtraContactIDs(messages []*dto.HistoryMessage) []string {
	ids := make([]string, 0)

	for _, m := range messages {
		if m.ReactedMetadata != nil {
			ids = append(ids, m.ReactedMetadata.ContactID)
		}

		if m.ReplyTo != nil {
			ids = append(ids, m.ReplyTo.SenderID)
		}

		if m.DeletedBy != nil {
			ids = append(ids, m.DeletedBy.ContactID)
		}

		for _, f := range m.Failures {
			ids = append(ids, f.MemberID)
		}
	}

	return ids
}

// fetchParticipantMap fetches the participant map for the given domain ID and IDs.
// It returns a map of IDs to MessageSender objects from the imap.
// If there are no IDs provided, it returns an empty map and no error.
// If there is an error while fetching the participants, it returns an error.
func (s *messageHistory) fetchParticipantMap(ctx context.Context, readerIss string, domainID int32, internal []*threadv1.ThreadMember, internalContactIDs ...string) (map[string]*dto.MessageSender, error) {
	if len(internal) == 0 && len(internalContactIDs) == 0 {
		return make(map[string]*dto.MessageSender), nil
	}

	uniqunesMap := make(map[string]*threadv1.ThreadMember)
	for _, member := range internal {
		uniqunesMap[member.GetContactId()] = member
	}

	ids := slices.Collect(maps.Keys(uniqunesMap))
	concatad := slices.Concat(ids, internalContactIDs)

	external, err := s.contactClient.SearchContact(ctx, &contact.SearchContactRequest{
		Fields:   participantFields,
		DomainId: domainID,
		Size:     int32(len(concatad)),
		Ids:      concatad,
	})
	if err != nil {
		return nil, err
	}

	return senderMap(readerIss, external.GetContacts(), internal), nil
}

// participantFields lists the contact-card fields requested for message senders,
// reactors and variable setters. "chat_display_name" is required so external
// readers can see an operator's chat display name.
var participantFields = []string{"id", "issuer_id", "type", "subject_id", "username", "name", "is_bot", "chat_display_name"}

// senderMap resolves contacts into history's sender shape as seen by readerIss;
// member id and role come from members.
func senderMap(readerIss string, contacts []*contact.Contact, members []*threadv1.ThreadMember) map[string]*dto.MessageSender {
	byContact := make(map[string]*threadv1.ThreadMember, len(members))
	for _, m := range members {
		byContact[m.GetContactId()] = m
	}

	res := make(map[string]*dto.MessageSender, len(contacts))
	for _, p := range contacts {
		mem := byContact[p.GetId()]
		res[p.GetId()] = &dto.MessageSender{
			ContactID: p.GetId(),
			Sub:       p.GetSubject(),
			Iss:       p.GetIssId(),
			Type:      p.GetType(),
			Name:      contactDisplayName(readerIss, p),
			IsBot:     p.GetIsBot(),
			MemberID:  mem.GetId(),
			Role:      int(mem.GetRole()),
			Username:  p.GetUsername(),
		}
	}

	return res
}

func enrichContact(member *dto.MessageSender, imap map[string]*dto.MessageSender) {
	if member == nil {
		return
	}

	contact, ok := imap[member.ContactID]
	if !ok || contact == nil {
		return
	}

	member.Sub = contact.Sub
	member.Iss = contact.Iss
	member.Type = contact.Type
	member.Name = contact.Name
	member.Username = contact.Username
	member.IsBot = contact.IsBot
}

// enrichResponse enriches the search message history response by replacing the receiver and sender IDs
// with the corresponding message sender objects from the imap.
func (s *messageHistory) enrichResponse(resp *dto.SearchMessageHistoryResponse, _ []*threadv1.ThreadMember, imap map[string]*dto.MessageSender) {
	enrichMessages(resp.Messages, imap)
}

func enrichMessages(messages []*dto.HistoryMessage, imap map[string]*dto.MessageSender) {
	for _, m := range messages {
		m.Sender = imap[m.SenderID]
		enrichContact(m.DeletedBy, imap)

		for _, f := range m.Failures {
			f.Member = imap[f.MemberID]
		}

		if m.ReplyTo != nil {
			m.ReplyTo.Sender = imap[m.ReplyTo.SenderID]
		}

		if m.ReactedMetadata != nil && imap[m.ReactedMetadata.ContactID] != nil {
			c := imap[m.ReactedMetadata.ContactID]
			m.ReactedMetadata.ReactedBy = &api.ThreadMember{
				Contact: &api.Contact{
					Iss:      c.Iss,
					Type:     c.Type,
					Name:     c.Name,
					Username: c.Username,
					Sub:      c.Sub,
					IsBot:    c.IsBot,
				},
				Role:        0,
				Permissions: nil,
			}
		}
	}
}
