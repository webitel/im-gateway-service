package dto

import (
	api "github.com/webitel/im-gateway-service/gen/go/gateway/v1"
	threadv1 "github.com/webitel/im-gateway-service/gen/go/thread/v1"
)

type HistoryMessageCursor struct {
	ID     string `json:"id"`
	Before bool
	Around bool
}

// SystemMessageAllowList mirrors im-thread-service's SystemMessageAllowList
// wire message: nil means "no restriction" (field omitted on the wire, the
// default when the caller's session has no Application); non-nil (even with
// an empty Types slice) means "restricted" — an empty slice blocks every
// system message, a non-empty slice allows only those subtypes.
type SystemMessageAllowList struct {
	Types []string
}

type SearchMessageHistoryRequest struct {
	Fields                 []string              `json:"fields,omitempty"`
	IDs                    []string              `json:"ids,omitempty"`
	ThreadIDs              []string              `json:"thread_ids,omitempty"`
	SenderIDs              []string              `json:"sender_ids,omitempty"`
	ReceiverIDs            []string              `json:"receiver_ids,omitempty"`
	Types                  []int32               `json:"types,omitempty"`
	DomainID               int32                 `json:"domain_id"`
	Cursor                 *HistoryMessageCursor `json:"cursor,omitempty"`
	Size                   uint32                `json:"size"`
	CallerID               string
	SystemCall             bool
	SystemMessageAllowList *SystemMessageAllowList
	ConversationID         string
}

type SearchMessagesRequest struct {
	Fields                 []string              `json:"fields,omitempty"`
	Term                   string                `json:"q"`
	ThreadID               string                `json:"thread_id,omitempty"`
	SenderIDs              []string              `json:"sender_ids,omitempty"`
	Types                  []int32               `json:"types,omitempty"`
	DomainID               int32                 `json:"domain_id"`
	Cursor                 *HistoryMessageCursor `json:"cursor,omitempty"`
	Size                   uint32                `json:"size"`
	CallerID               string
	SystemMessageAllowList *SystemMessageAllowList
}

type HistoryDocument struct {
	ID        string `json:"id"`
	MessageID string `json:"message_id"`
	FileID    int64  `json:"file_id"`
	Name      string `json:"name"`
	Mime      string `json:"mime"`
	Size      int64  `json:"size"`
	CreatedAt int64  `json:"created_at"`
	URL       string `json:"url"`
}

type HistoryImage struct {
	ID        string `json:"id"`
	MessageID string `json:"message_id"`
	FileID    int64  `json:"file_id"`
	Mime      string `json:"mime"`
	Width     int32  `json:"width"`
	Height    int32  `json:"height"`
	CreatedAt int64  `json:"created_at"`
	URL       string `json:"url"`
}

type APIInteractiveCallbackWrapper struct {
	*api.InteractiveCallback

	ContactID string
}

type HistoryReplyTo struct {
	MessageID      string  `json:"message_id"`
	SenderID       string  `json:"sender_id"`
	Type           string  `json:"type"`
	Body           string  `json:"body"`
	CreatedAt      int64   `json:"created_at"`
	AttachmentKind *string `json:"attachment_kind,omitempty"`
	AttachmentName *string `json:"attachment_name,omitempty"`
	AttachmentMime *string `json:"attachment_mime,omitempty"`

	AttachmentAddress *string `json:"attachment_address,omitempty"`
	IsDeleted         bool    `json:"is_deleted,omitempty"`

	Sender *MessageSender `json:"sender,omitempty"`
}

type HistoryMessage struct {
	ID        string            `json:"id"`
	ThreadID  string            `json:"thread_id"`
	SenderID  string            `json:"sender_id"`
	Type      int32             `json:"type"`
	Body      string            `json:"body"`
	Metadata  map[string]any    `json:"metadata,omitempty"`
	CreatedAt int64             `json:"created_at"`
	UpdatedAt int64             `json:"updated_at"`
	Seq       int64             `json:"seq,omitempty"`
	Documents []HistoryDocument `json:"documents,omitempty"`
	Images    []HistoryImage    `json:"images,omitempty"`

	Sender          *MessageSender       `json:"sender"`
	Location        *api.MessageLocation `json:"location"`
	Contact         *api.MessageContact  `json:"contact"`
	Interactive     *api.Interactive     `json:"interactive"`
	System          *api.System          `json:"system"`
	ReactedMetadata *APIInteractiveCallbackWrapper
	ReplyTo         *HistoryReplyTo `json:"reply_to,omitempty"`

	// ForwardOrigin carries no enriched sender: the original author is usually
	// not a member of this chat, so SenderName is the only usable label.
	ForwardOrigin *api.ForwardOrigin `json:"forward_origin,omitempty"`

	// Reactions are the emoji aggregates currently on the message.
	Reactions []*api.MessageReaction `json:"reactions,omitempty"`

	// Deleted marks a message removed by its author; its content fields arrive
	// empty from im-thread-service. The removed text stays reachable through
	// GetMessageRevisions.
	Deleted   bool           `json:"deleted,omitempty"`
	DeletedAt int64          `json:"deleted_at,omitempty"`
	DeletedBy *MessageSender `json:"deleted_by,omitempty"`

	RevisionCount int32 `json:"revision_count,omitempty"`

	// Failures are the members the message could not be delivered to.
	Failures []*MessageFailure `json:"failures,omitempty"`

	ConversationID string `json:"conversation_id,omitempty"`

	// OriginThreadID is the thread the message was originally posted in when it
	// differs from ThreadID: the message comes from a thread absorbed into the
	// requested one by a contact merge. Empty otherwise.
	OriginThreadID string `json:"origin_thread_id,omitempty"`
}

type MessageRevision struct {
	Version   int32                     `json:"version"`
	Action    api.MessageRevisionAction `json:"action"`
	Body      string                    `json:"body"`
	ChangedBy *MessageSender            `json:"changed_by,omitempty"`
	ChangedAt int64                     `json:"changed_at"`
}

type GetMessageRevisionsRequest struct {
	MessageID string
	DomainID  int32
	CallerID  string
}

// GetUpdatesRequest asks for every thread changed for the caller since an opaque cursor.
type GetUpdatesRequest struct {
	Cursor                 string
	DomainID               int32
	CallerID               string
	SystemMessageAllowList *SystemMessageAllowList
}

// GetUpdatesResponse is the diff a client applies on top of its UI.
type GetUpdatesResponse struct {
	Cursor  string
	Resync  bool
	Threads []*ThreadUpdates
}

type ThreadTags struct {
	Items []string
}

// ThreadUpdates is one changed thread; messages are in their current state, UpdatedAt holds edited_at.
type ThreadUpdates struct {
	ThreadID          string
	Left              bool
	UnreadCount       int64
	Dialog            *api.Thread
	RawDialog         *threadv1.Thread
	TopMessage        *HistoryMessage
	Messages          []*HistoryMessage
	DeletedMessageIDs []string
	DeletedMessages   []*DeletedMessage
	MemberChanges     []*ThreadMemberChange
	ReadStates        []*MemberReadState
	// Tags is nil when the caller's tags did not change since cursor.
	Tags *ThreadTags
	// ContactCandidatesChanged: the thread's CRM contact candidates changed
	// since cursor, the client re-reads them.
	ContactCandidatesChanged bool
	// From are the thread members as im-thread returns them.
	From []*threadv1.ThreadMember
}

// DeletedMessage is a message deleted since the cursor; DeletedByID is the deleter's contact.
type DeletedMessage struct {
	ID          string         `json:"id"`
	DeletedAt   int64          `json:"deleted_at"`
	DeletedByID string         `json:"-"`
	DeletedBy   *MessageSender `json:"deleted_by,omitempty"`
	// ReplacedBy is the retry that replaced this failed message; empty for a plain delete.
	ReplacedBy string `json:"replaced_by,omitempty"`
}

// ThreadMemberChange is a join/leave; Action is a gateway/v1 ThreadMemberChangeAction.
type ThreadMemberChange struct {
	ContactID string         `json:"-"`
	Member    *MessageSender `json:"member,omitempty"`
	Action    int32          `json:"action"`
	ByID      string         `json:"-"`
	By        *MessageSender `json:"by,omitempty"`
}

// MemberReadState is one member's delivery/read horizon in a thread, as
// per-thread message seq (0 = nothing reached that state yet).
type MemberReadState struct {
	MemberID         string         `json:"member_id"`
	DeliveredUpToSeq int64          `json:"delivered_up_to_seq"`
	ReadUpToSeq      int64          `json:"read_up_to_seq"`
	Member           *MessageSender `json:"member,omitempty"`
}

type Cursors struct {
	After  *HistoryMessageCursor `json:"after,omitempty"`
	Before *HistoryMessageCursor `json:"before,omitempty"`
}

type Paging struct {
	Cursors Cursors `json:"cursors"`
}

type SearchMessageHistoryResponse struct {
	Messages       []*HistoryMessage     `json:"messages"`
	NextCursor     *HistoryMessageCursor `json:"next_cursor,omitempty"`
	PrevCursor     *HistoryMessageCursor
	MessageSenders []*MessageSender `json:"message_senders"`
	// UpdatesCursor is the GetUpdates cursor read before this page.
	UpdatesCursor string `json:"updates_cursor,omitempty"`
}

type SearchLeftThreadsMessageHistoryRequest struct {
	Fields                 []string              `json:"fields,omitempty"`
	ThreadID               string                `json:"thread_id"`
	SenderIDs              []string              `json:"sender_ids,omitempty"`
	Types                  []int32               `json:"types,omitempty"`
	PeriodFrom             int64                 `json:"period_from,omitempty"`
	PeriodTo               int64                 `json:"period_to,omitempty"`
	DomainID               int32                 `json:"domain_id"`
	CallerID               string                `json:"-"`
	Cursor                 *HistoryMessageCursor `json:"cursor,omitempty"`
	Size                   uint32                `json:"size"`
	SystemMessageAllowList *SystemMessageAllowList
}

type MessageSender struct {
	ContactID string `json:"-"`
	Sub       string `json:"subject"`
	Iss       string `json:"issuer"`
	Type      string `json:"type"`
	Name      string `json:"user_name"`
	IsBot     bool   `json:"is_bot"`
	MemberID  string `json:"member_id"`
	Role      int    `json:"role"`
	Username  string `json:"username"`
}

func NewMessageSender(sub, iss, senderType, name, username string, isBot bool) *MessageSender {
	return &MessageSender{
		Sub:      sub,
		Iss:      iss,
		Type:     senderType,
		Name:     name,
		IsBot:    isBot,
		Username: username,
	}
}

// MessageFailure is a member a message could not reach, with the provider's reason.
type MessageFailure struct {
	MemberID     string
	Member       *MessageSender
	ErrorCode    string
	ErrorMessage string
}
