package imthread

import (
	"testing"

	threadv1 "github.com/webitel/im-gateway-service/gen/go/thread/v1"
	"github.com/webitel/im-gateway-service/internal/service/dto"
)

func TestToSearchMessageHistoryRequest_SystemCall(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		systemCall bool
		wantSet    bool
	}{
		{name: "member read leaves system_call unset", systemCall: false, wantSet: false},
		{name: "system read sets system_call", systemCall: true, wantSet: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			req := toSearchMessageHistoryRequest(&dto.SearchMessageHistoryRequest{
				ThreadIDs:  []string{"thread"},
				DomainID:   1,
				CallerID:   "caller",
				SystemCall: tt.systemCall,
			})

			if got := req.SystemCall != nil; got != tt.wantSet {
				t.Fatalf("system_call set = %v, want %v", got, tt.wantSet)
			}

			if req.GetSystemCall() != tt.systemCall {
				t.Fatalf("system_call = %v, want %v", req.GetSystemCall(), tt.systemCall)
			}

			if req.GetDomainId() != 1 || req.GetCallerId() != "caller" || req.GetThreadId() != "thread" {
				t.Fatalf("unexpected request: %+v", req)
			}
		})
	}
}

// Messages of a thread absorbed by a contact merge keep their origin thread.
func TestMapMessages_OriginThreadID(t *testing.T) {
	t.Parallel()

	got := mapMessages([]*threadv1.HistoryMessage{
		{Id: "own", ThreadId: "survivor"},
		{Id: "absorbed", ThreadId: "absorbed", OriginThreadId: "absorbed"},
	})

	if got[0].OriginThreadID != "" || got[1].OriginThreadID != "absorbed" {
		t.Fatalf("origin thread ids = %q, %q, want empty and absorbed", got[0].OriginThreadID, got[1].OriginThreadID)
	}
}
