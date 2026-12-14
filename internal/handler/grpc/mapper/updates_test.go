package mapper_test

import (
	"testing"

	pb "github.com/webitel/im-gateway-service/gen/go/gateway/v1"
	"github.com/webitel/im-gateway-service/internal/handler/grpc/mapper"
	"github.com/webitel/im-gateway-service/internal/service/dto"
)

// Contacts in updates use history's ThreadMember shape; messages keep only UI fields.
func TestMapToGetUpdatesProto(t *testing.T) {
	sender := &dto.MessageSender{ContactID: "c1", Sub: "3", Iss: "webitel", Type: "webitel", Name: "Admin", Username: "adm", MemberID: "m1", Role: 3}

	got := mapper.MapToGetUpdatesProto(&dto.GetUpdatesResponse{
		Cursor: "900",
		Threads: []*dto.ThreadUpdates{{
			ThreadID:          "t1",
			Dialog:            &pb.Thread{Id: "t1", Subject: "new"},
			TopMessage:        &dto.HistoryMessage{ID: "top", Sender: sender},
			Messages:          []*dto.HistoryMessage{{ID: "msg", Seq: 2, Body: "hi", Sender: sender, UpdatedAt: 1700}},
			DeletedMessageIDs: []string{"gone"},
			DeletedMessages:   []*dto.DeletedMessage{{ID: "gone", DeletedAt: 1800, DeletedBy: sender}},
			MemberChanges:     []*dto.ThreadMemberChange{{Member: sender, By: sender, Action: int32(pb.ThreadMemberChangeAction_THREAD_MEMBER_CHANGE_ACTION_JOINED)}},
			ReadStates:        []*dto.MemberReadState{{MemberID: "c1", ReadUpToSeq: 1, Member: sender}},
		}},
	})

	if got.GetCursor() != "900" || got.GetResync() || len(got.GetThreads()) != 1 {
		t.Fatalf("header = %+v", got)
	}

	th := got.GetThreads()[0]
	if th.GetDialog().GetSubject() != "new" || th.GetTopMessage().GetId() != "top" || len(th.GetDeletedMessageIds()) != 1 {
		t.Fatalf("thread = %+v", th)
	}

	msg := th.GetMessages()[0]
	if msg.GetId() != "msg" || msg.GetSeq() != 2 || msg.GetBody() != "hi" || msg.GetEditedAt() != 1700 {
		t.Errorf("message = %+v", msg)
	}

	for name, m := range map[string]*pb.ThreadMember{
		"sender":      msg.GetSender(),
		"member":      th.GetMemberChanges()[0].GetMember(),
		"by":          th.GetMemberChanges()[0].GetBy(),
		"read member": th.GetReadStates()[0].GetMember(),
		"deleted by":  th.GetDeletedMessages()[0].GetDeletedBy(),
	} {
		c := m.GetContact()
		if m.GetId() != "m1" || m.GetRole() != pb.ThreadRole_ROLE_OWNER || c.GetSub() != "3" || c.GetName() != "Admin" || c.GetUsername() != "adm" {
			t.Errorf("%s = %+v, want history-shaped ThreadMember", name, m)
		}
	}

	if d := th.GetDeletedMessages()[0]; d.GetId() != "gone" || d.GetDeletedAt() != 1800 {
		t.Errorf("deleted message = %+v", d)
	}

	if th.GetMemberChanges()[0].GetAction() != pb.ThreadMemberChangeAction_THREAD_MEMBER_CHANGE_ACTION_JOINED {
		t.Errorf("action = %v", th.GetMemberChanges()[0].GetAction())
	}
}

// History carries the same GetUpdates cursor the client resumes from.
func TestMapToSearchHistoryProto_UpdatesCursor(t *testing.T) {
	got := mapper.MapToSearchHistoryProto(&dto.SearchMessageHistoryResponse{UpdatesCursor: "92547098"})

	if got.GetUpdatesCursor() != "92547098" {
		t.Errorf("updates_cursor = %q, want 92547098", got.GetUpdatesCursor())
	}
}

func TestMapToGetUpdatesProto_Failures(t *testing.T) {
	member := &dto.MessageSender{ContactID: "c1", Name: "Agent", MemberID: "m1", Role: 1}

	got := mapper.MapToGetUpdatesProto(&dto.GetUpdatesResponse{Threads: []*dto.ThreadUpdates{{
		ThreadID: "t1",
		Messages: []*dto.HistoryMessage{{
			ID:       "msg",
			Failures: []*dto.MessageFailure{{MemberID: "c1", Member: member, ErrorCode: "recipient_blocked", ErrorMessage: "Recipient is unavailable"}},
		}},
	}}})

	f := got.GetThreads()[0].GetMessages()[0].GetFailures()[0]
	if f.GetMember().GetId() != "m1" || f.GetMember().GetContact().GetName() != "Agent" ||
		f.GetError().GetCode() != "recipient_blocked" || f.GetError().GetMessage() != "Recipient is unavailable" {
		t.Fatalf("failure = %+v", f)
	}
}

// A history message names the members it failed to reach, in the same shape as GetUpdates failures.
func TestMapToSearchHistoryProto_Failures(t *testing.T) {
	member := &dto.MessageSender{ContactID: "c1", Name: "Ivan", MemberID: "m1", Role: 1}

	got := mapper.MapToSearchHistoryProto(&dto.SearchMessageHistoryResponse{Messages: []*dto.HistoryMessage{{
		ID:       "msg",
		Failures: []*dto.MessageFailure{{MemberID: "c1", Member: member, ErrorCode: "403", ErrorMessage: "bot was blocked by the user"}},
	}}})

	f := got.GetItems()[0].GetFailures()[0]
	if f.GetMember().GetId() != "m1" || f.GetMember().GetContact().GetName() != "Ivan" ||
		f.GetError().GetCode() != "403" || f.GetError().GetMessage() != "bot was blocked by the user" {
		t.Fatalf("failure = %+v", f)
	}
}

// The caller's tags pass through only when they changed; empty items means every tag was removed.
func TestMapToGetUpdatesProto_Tags(t *testing.T) {
	got := mapper.MapToGetUpdatesProto(&dto.GetUpdatesResponse{Threads: []*dto.ThreadUpdates{
		{ThreadID: "snoozed", Tags: &dto.ThreadTags{Items: []string{"snoozed"}}},
		{ThreadID: "cleared", Tags: &dto.ThreadTags{}},
		{ThreadID: "untouched"},
	}})

	if tags := got.GetThreads()[0].GetTags(); tags == nil || len(tags.GetItems()) != 1 {
		t.Errorf("snoozed: tags = %v", tags)
	}

	if tags := got.GetThreads()[1].GetTags(); tags == nil || len(tags.GetItems()) != 0 {
		t.Errorf("cleared: tags = %v, want present and empty", tags)
	}

	if tags := got.GetThreads()[2].GetTags(); tags != nil {
		t.Errorf("untouched: tags = %v, want absent", tags)
	}
}

// replaced_by reaches the client only for a deletion caused by a retry.
func TestMapToGetUpdatesProto_DeletedMessageReplacedBy(t *testing.T) {
	got := mapper.MapToGetUpdatesProto(&dto.GetUpdatesResponse{Threads: []*dto.ThreadUpdates{{
		ThreadID: "t1",
		DeletedMessages: []*dto.DeletedMessage{
			{ID: "failed", DeletedAt: 1800, ReplacedBy: "retry"},
			{ID: "plain", DeletedAt: 1900},
		},
	}}})

	deleted := got.GetThreads()[0].GetDeletedMessages()
	if len(deleted) != 2 {
		t.Fatalf("deleted messages = %+v", deleted)
	}

	if r := deleted[0].GetReplacedBy(); r != "retry" {
		t.Errorf("retry: replaced_by = %q, want retry", r)
	}

	if r := deleted[1].GetReplacedBy(); r != "" {
		t.Errorf("plain delete: replaced_by = %q, want empty", r)
	}
}

// The client learns that the thread's CRM contact candidates changed.
func TestMapToGetUpdatesProto_ContactCandidatesChanged(t *testing.T) {
	got := mapper.MapToGetUpdatesProto(&dto.GetUpdatesResponse{Threads: []*dto.ThreadUpdates{
		{ThreadID: "changed", ContactCandidatesChanged: true},
		{ThreadID: "untouched"},
	}})

	if !got.GetThreads()[0].GetContactCandidatesChanged() || got.GetThreads()[1].GetContactCandidatesChanged() {
		t.Errorf("flags = %v/%v, want true/false", got.GetThreads()[0].GetContactCandidatesChanged(), got.GetThreads()[1].GetContactCandidatesChanged())
	}
}

// GetUpdates carries the pressed button of an interactive message.
func TestMapToGetUpdatesProto_ReactedMetadata(t *testing.T) {
	reactor := &pb.ThreadMember{Contact: &pb.Contact{Sub: "3", Name: "Reactor"}}

	got := mapper.MapToGetUpdatesProto(&dto.GetUpdatesResponse{Threads: []*dto.ThreadUpdates{{
		ThreadID: "t1",
		Messages: []*dto.HistoryMessage{{
			ID: "msg",
			ReactedMetadata: &dto.APIInteractiveCallbackWrapper{InteractiveCallback: &pb.InteractiveCallback{
				ReactedBy: reactor, InReplyTo: "msg", ButtonCode: "btn_code", CallbackData: "btn_data", ReactedAt: 1700,
			}},
		}},
	}}})

	rm := got.GetThreads()[0].GetMessages()[0].GetReactedMetadata()
	if rm.GetButtonCode() != "btn_code" || rm.GetCallbackData() != "btn_data" || rm.GetReactedAt() != 1700 ||
		rm.GetInReplyTo() != "msg" || rm.GetReactedBy().GetContact().GetName() != "Reactor" {
		t.Fatalf("reacted_metadata = %+v", rm)
	}
}

func TestConversationIDInHistoryAndUpdatesProto(t *testing.T) {
	const conv = "0193a7d9-02c4-7b1a-8e55-6f0a2d3c4b11"

	history := mapper.MapToSearchHistoryProto(&dto.SearchMessageHistoryResponse{
		Messages: []*dto.HistoryMessage{{ID: "m1", ConversationID: conv}},
	})
	if got := history.GetItems()[0].GetConversationId(); got != conv {
		t.Errorf("history conversation = %q, want %q", got, conv)
	}

	updates := mapper.MapToGetUpdatesProto(&dto.GetUpdatesResponse{Threads: []*dto.ThreadUpdates{{
		ThreadID: "t1",
		Messages: []*dto.HistoryMessage{{ID: "m1", ConversationID: conv}},
	}}})
	if got := updates.GetThreads()[0].GetMessages()[0].GetConversationId(); got != conv {
		t.Errorf("updates conversation = %q, want %q", got, conv)
	}

	req := mapper.MapSearchMessageHistoryRequestToDTO(&pb.SearchMessageHistoryRequest{ThreadId: "t1", ConversationId: conv})
	if req.ConversationID != conv {
		t.Errorf("request conversation = %q, want %q", req.ConversationID, conv)
	}
}
