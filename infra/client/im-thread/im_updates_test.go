package imthread

import (
	"testing"

	api "github.com/webitel/im-gateway-service/gen/go/gateway/v1"
	threadv1 "github.com/webitel/im-gateway-service/gen/go/thread/v1"
)

func TestToUpdatesResponseDTO(t *testing.T) {
	out := ToUpdatesResponseDTO(&threadv1.GetUpdatesResponse{
		Cursor: "900",
		Threads: []*threadv1.ThreadUpdates{{
			ThreadId: "t1", UnreadCount: 2,
			Dialog:            &threadv1.Thread{Id: "t1"},
			TopMessage:        &threadv1.UpdatedMessage{Id: "top", SenderId: "c1"},
			Messages:          []*threadv1.UpdatedMessage{{Id: "m1", Seq: 2, SenderId: "c1", Body: "current", EditedAt: 1700}},
			DeletedMessageIds: []string{"m0"},
			MemberChanges: []*threadv1.ThreadMemberChange{{
				ContactId: "c2", ById: "c1", Action: threadv1.ThreadMemberChangeAction_THREAD_MEMBER_CHANGE_ACTION_LEFT,
			}},
			ReadStates: []*threadv1.MemberReadState{{MemberId: "c2", DeliveredUpToSeq: 5, ReadUpToSeq: 4}},
			Members:    []*threadv1.ThreadMember{{ContactId: "c1"}},
		}},
	})

	if out.Cursor != "900" || out.Resync || len(out.Threads) != 1 {
		t.Fatalf("header = %+v", out)
	}

	th := out.Threads[0]
	if th.ThreadID != "t1" || th.UnreadCount != 2 || th.RawDialog.GetId() != "t1" || len(th.From) != 1 {
		t.Errorf("thread = %+v", th)
	}

	if m := th.Messages[0]; m.ID != "m1" || m.Body != "current" || m.UpdatedAt != 1700 || m.SenderID != "c1" {
		t.Errorf("message = %+v", m)
	}

	if th.TopMessage == nil || th.TopMessage.ID != "top" {
		t.Errorf("top message = %+v", th.TopMessage)
	}

	if mc := th.MemberChanges[0]; mc.ContactID != "c2" || mc.ByID != "c1" || mc.Action != int32(api.ThreadMemberChangeAction_THREAD_MEMBER_CHANGE_ACTION_LEFT) {
		t.Errorf("member change = %+v", mc)
	}

	if rs := th.ReadStates[0]; rs.DeliveredUpToSeq != 5 || rs.ReadUpToSeq != 4 {
		t.Errorf("read state = %+v", rs)
	}
}

// A failed message keeps its failures through the history mapping updates reuse.
func TestToUpdatesResponseDTO_MessageFailures(t *testing.T) {
	out := ToUpdatesResponseDTO(&threadv1.GetUpdatesResponse{Threads: []*threadv1.ThreadUpdates{{
		ThreadId: "t1",
		Messages: []*threadv1.UpdatedMessage{{Id: "m1", Failures: []*threadv1.DeliveryFailure{
			{MemberId: "c2", Error: &threadv1.DeliveryError{Code: "403", Message: "blocked"}},
		}}},
	}}})

	got := out.Threads[0].Messages[0].Failures
	if len(got) != 1 || got[0].MemberID != "c2" || got[0].ErrorCode != "403" || got[0].ErrorMessage != "blocked" {
		t.Fatalf("failures = %+v", got)
	}
}

// A deletion keeps when it happened and the deleter's contact for the gateway to resolve.
func TestToUpdatesResponseDTO_DeletedMessages(t *testing.T) {
	out := ToUpdatesResponseDTO(&threadv1.GetUpdatesResponse{
		Threads: []*threadv1.ThreadUpdates{{
			ThreadId:          "t1",
			DeletedMessageIds: []string{"m0"},
			DeletedMessages: []*threadv1.DeletedMessage{{
				Id: "m0", DeletedAt: 1800, DeletedBy: &threadv1.ThreadMember{Id: "dlg-1", ContactId: "c1"},
			}},
		}},
	})

	got := out.Threads[0].DeletedMessages
	if len(got) != 1 || got[0].ID != "m0" || got[0].DeletedAt != 1800 || got[0].DeletedByID != "c1" {
		t.Fatalf("deleted messages = %+v", got)
	}
}

// A retry's replacement id passes through so clients drop the failed bubble instead of tombstoning it.
func TestToUpdatesResponseDTO_DeletedMessageReplacedBy(t *testing.T) {
	out := ToUpdatesResponseDTO(&threadv1.GetUpdatesResponse{
		Threads: []*threadv1.ThreadUpdates{{
			ThreadId: "t1",
			DeletedMessages: []*threadv1.DeletedMessage{
				{Id: "failed", DeletedAt: 1800, ReplacedBy: "retry"},
				{Id: "plain", DeletedAt: 1900},
			},
		}},
	})

	got := out.Threads[0].DeletedMessages
	if len(got) != 2 || got[0].ReplacedBy != "retry" || got[1].ReplacedBy != "" {
		t.Fatalf("deleted messages = %+v", got)
	}
}

// The candidates flag survives the im-thread -> gateway mapping.
func TestToUpdatesResponseDTO_ContactCandidatesChanged(t *testing.T) {
	out := ToUpdatesResponseDTO(&threadv1.GetUpdatesResponse{Threads: []*threadv1.ThreadUpdates{
		{ThreadId: "changed", ContactCandidatesChanged: true},
		{ThreadId: "untouched"},
	}})

	if !out.Threads[0].ContactCandidatesChanged || out.Threads[1].ContactCandidatesChanged {
		t.Fatalf("flags = %v/%v, want true/false", out.Threads[0].ContactCandidatesChanged, out.Threads[1].ContactCandidatesChanged)
	}
}

// A pressed button reaches the DTO with its reactor's contact for the gateway to resolve.
func TestToUpdatesResponseDTO_ReactedMetadata(t *testing.T) {
	out := ToUpdatesResponseDTO(&threadv1.GetUpdatesResponse{Threads: []*threadv1.ThreadUpdates{{
		ThreadId: "t1",
		Messages: []*threadv1.UpdatedMessage{{Id: "m1", ReactedMetadata: &threadv1.InteractiveCallback{
			ReactedBy: "c2", InReplyTo: "m1", ButtonCode: "btn_code", CallbackData: "btn_data", ReactedAt: 1700,
		}}},
	}}})

	got := out.Threads[0].Messages[0].ReactedMetadata
	if got == nil || got.ContactID != "c2" || got.GetInReplyTo() != "m1" || got.GetButtonCode() != "btn_code" ||
		got.GetCallbackData() != "btn_data" || got.GetReactedAt() != 1700 {
		t.Fatalf("reacted_metadata = %+v", got)
	}
}

func TestConversationIDSurvivesUpdatesAndHistory(t *testing.T) {
	const conv = "0193a7d9-02c4-7b1a-8e55-6f0a2d3c4b11"

	updates := ToUpdatesResponseDTO(&threadv1.GetUpdatesResponse{Threads: []*threadv1.ThreadUpdates{{
		ThreadId: "t1",
		Messages: []*threadv1.UpdatedMessage{{Id: "m1", ConversationId: conv}, {Id: "m2"}},
	}}})

	if got := updates.Threads[0].Messages[0].ConversationID; got != conv {
		t.Errorf("updates conversation = %q, want %q", got, conv)
	}

	if got := updates.Threads[0].Messages[1].ConversationID; got != "" {
		t.Errorf("message outside a conversation got %q", got)
	}

	history := ToSearchHistoryResponseDTO(&threadv1.SearchMessageHistoryResponse{
		Items: []*threadv1.HistoryMessage{{Id: "m1", ConversationId: conv}},
	})

	if got := history.Messages[0].ConversationID; got != conv {
		t.Errorf("history conversation = %q, want %q", got, conv)
	}
}
