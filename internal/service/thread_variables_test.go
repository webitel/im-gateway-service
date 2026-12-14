package service

import (
	"testing"

	gtwthread "github.com/webitel/im-gateway-service/gen/go/gateway/v1"
	threadv1 "github.com/webitel/im-gateway-service/gen/go/thread/v1"
)

func TestVariableScope_GatewayMatchesThread(t *testing.T) {
	t.Parallel()

	if len(gtwthread.VariableScope_name) != len(threadv1.VariableScope_name) {
		t.Fatalf("scope count differs: gateway %d, thread %d", len(gtwthread.VariableScope_name), len(threadv1.VariableScope_name))
	}

	for value, name := range gtwthread.VariableScope_name {
		if got := threadv1.VariableScope(value).String(); got != name {
			t.Errorf("scope %d: gateway %s, thread %s", value, name, got)
		}
	}
}
