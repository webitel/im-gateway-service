package service

import (
	"context"
	"log/slog"
	"reflect"
	"slices"
	"testing"

	contactv1 "github.com/webitel/im-gateway-service/gen/go/contact/v1"
	gtwthread "github.com/webitel/im-gateway-service/gen/go/gateway/v1"
	threadv1 "github.com/webitel/im-gateway-service/gen/go/thread/v1"
	imcontact "github.com/webitel/im-gateway-service/infra/client/im-contact"
	imthread "github.com/webitel/im-gateway-service/infra/client/im-thread"
)

var (
	contactData = map[string]*contactv1.Contact{
		"1": {
			Id:       "1",
			Name:     "Contact One",
			Subject:  "1",
			IssId:    "1",
			Username: "one",
		},
		"2": {
			Id:       "2",
			Name:     "Contact Two",
			IssId:    "1",
			Subject:  "2",
			Username: "two",
		},
		"3": {
			Id:       "3",
			Name:     "Contact Three",
			IssId:    "1",
			Subject:  "3",
			Username: "three",
		},
	}
)

func Test_convertToThread(t *testing.T) {
	tests := []struct {
		name string // description of this test case
		// Named input parameters for target function.
		readerIss   string
		thr         *threadv1.Thread
		contactData map[string]*contactv1.Contact
		want        *gtwthread.Thread
	}{
		{
			name:      "Test with a simple thread and valid contact data",
			readerIss: WebitelIssuer,
			thr: &threadv1.Thread{
				Id:          "thread1",
				Kind:        threadv1.ThreadKind_DIRECT,
				Subject:     "thread1",
				Description: "This is thread one",
				Members: []*threadv1.ThreadMember{
					{
						Id:        "member1",
						Role:      threadv1.ThreadRole_ROLE_OWNER,
						ContactId: "1",
					},
					{
						Id:        "member2",
						Role:      threadv1.ThreadRole_ROLE_OWNER,
						ContactId: "2",
					},
				},
			},
			contactData: contactData,
			want: &gtwthread.Thread{
				Id:          "thread1",
				Subject:     "thread1",
				Type:        gtwthread.ThreadKind_DIRECT,
				Description: "This is thread one",
				Members: []*gtwthread.ThreadMember{
					{
						Id:   "member1",
						Role: gtwthread.ThreadRole_ROLE_OWNER,
						Contact: &gtwthread.Contact{
							Name:     "Contact One",
							Iss:      "1",
							Sub:      "1",
							Username: "one",
						},
					},
					{
						Id:   "member2",
						Role: gtwthread.ThreadRole_ROLE_OWNER,
						Contact: &gtwthread.Contact{
							Name:     "Contact Two",
							Iss:      "1",
							Sub:      "2",
							Username: "two",
						},
					},
				},
			},
		},
		{
			name:        "external reader sees operator chat display name",
			readerIss:   "portal",
			thr:         singleMemberThread("op"),
			contactData: map[string]*contactv1.Contact{"op": operatorContact("Support")},
			want:        singleMemberWant("Support", WebitelIssuer, "op", "operator"),
		},
		{
			name:        "webitel reader sees operator real name",
			readerIss:   WebitelIssuer,
			thr:         singleMemberThread("op"),
			contactData: map[string]*contactv1.Contact{"op": operatorContact("Support")},
			want:        singleMemberWant("Real Name", WebitelIssuer, "op", "operator"),
		},
		{
			name:        "system reader with empty issuer sees operator real name",
			readerIss:   "",
			thr:         singleMemberThread("op"),
			contactData: map[string]*contactv1.Contact{"op": operatorContact("Support")},
			want:        singleMemberWant("Real Name", WebitelIssuer, "op", "operator"),
		},
		{
			name:        "external reader sees real name when operator chat display name is empty",
			readerIss:   "portal",
			thr:         singleMemberThread("op"),
			contactData: map[string]*contactv1.Contact{"op": operatorContact("")},
			want:        singleMemberWant("Real Name", WebitelIssuer, "op", "operator"),
		},
		{
			name:      "external reader never sees chat display name of non-operator contact",
			readerIss: "portal",
			thr:       singleMemberThread("cust"),
			contactData: map[string]*contactv1.Contact{"cust": {
				Id:              "cust",
				Name:            "Real Name",
				ChatDisplayName: "Support",
				Subject:         "cust",
				IssId:           "portal",
				Username:        "customer",
			}},
			want: singleMemberWant("Real Name", "portal", "cust", "customer"),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := convertToThread(tt.readerIss, tt.thr, tt.contactData)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("convertToThread() = got %v, want %v", got, tt.want)
			}
		})
	}
}

// operatorContact returns a contact owned by the "webitel" issuer, i.e. an operator.
func operatorContact(chatDisplayName string) *contactv1.Contact {
	return &contactv1.Contact{
		Id:              "op",
		Name:            "Real Name",
		ChatDisplayName: chatDisplayName,
		Subject:         "op",
		IssId:           WebitelIssuer,
		Username:        "operator",
	}
}

// singleMemberThread returns a direct thread whose only member is contactID.
func singleMemberThread(contactID string) *threadv1.Thread {
	return &threadv1.Thread{
		Id:   "thread1",
		Kind: threadv1.ThreadKind_DIRECT,
		Members: []*threadv1.ThreadMember{
			{
				Id:        "member1",
				Role:      threadv1.ThreadRole_ROLE_OWNER,
				ContactId: contactID,
			},
		},
	}
}

// singleMemberWant is the expected conversion of singleMemberThread for a member
// contact with the given display name, issuer, subject and username.
func singleMemberWant(name, iss, sub, username string) *gtwthread.Thread {
	return &gtwthread.Thread{
		Id:   "thread1",
		Type: gtwthread.ThreadKind_DIRECT,
		Members: []*gtwthread.ThreadMember{
			{
				Id:   "member1",
				Role: gtwthread.ThreadRole_ROLE_OWNER,
				Contact: &gtwthread.Contact{
					Name:     name,
					Iss:      iss,
					Sub:      sub,
					Username: username,
				},
			},
		},
	}
}

func Test_thread_Search(t *testing.T) {
	tests := []struct {
		name string // description of this test case
		// Named input parameters for receiver constructor.
		logger        *slog.Logger
		threadClient  *imthread.ThreadClient
		contactClient *imcontact.Client
		// Named input parameters for target function.
		searchQuery *gtwthread.ThreadSearchRequest
		want        []*gtwthread.Thread
		want2       bool
		wantErr     bool
	}{
		// TODO: Add test cases.
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			th := NewThread(tt.logger, tt.threadClient, tt.contactClient, nil)
			got, got2, gotErr := th.Search(context.Background(), tt.searchQuery)
			if gotErr != nil {
				if !tt.wantErr {
					t.Errorf("Search() failed: %v", gotErr)
				}
				return
			}
			if tt.wantErr {
				t.Fatal("Search() succeeded unexpectedly")
			}
			// TODO: update the condition below to compare got with tt.want.
			if true {
				t.Errorf("Search() = %v, want %v", got, tt.want)
			}
			if true {
				t.Errorf("Search() = %v, want %v", got2, tt.want2)
			}
		})
	}
}

func Test_thread_collectUniqueContactsFromThread(t *testing.T) {
	tests := []struct {
		name    string
		threads []*threadv1.Thread
		want    []string
	}{
		{
			name: "collects unique ids from members last message and variables",
			threads: []*threadv1.Thread{
				{
					Members: []*threadv1.ThreadMember{
						{ContactId: "contact-1"},
						{ContactId: "contact-2"},
						{ContactId: "contact-1"},
					},
					LastMsg: &threadv1.HistoryMessage{SenderId: "contact-3"},
					Variables: &threadv1.ThreadVariables{
						Variables: map[string]*threadv1.VariableEntry{
							"a": {SetBy: "contact-4"},
							"b": {SetBy: "contact-2"},
						},
					},
				},
				{
					Members: []*threadv1.ThreadMember{
						{ContactId: "contact-5"},
					},
					LastMsg: &threadv1.HistoryMessage{SenderId: "contact-4"},
				},
			},
			want: []string{"contact-1", "contact-2", "contact-3", "contact-4", "contact-5"},
		},
		{
			name: "does not include empty ids",
			threads: []*threadv1.Thread{
				{
					Members: []*threadv1.ThreadMember{
						{ContactId: ""},
						{ContactId: "contact-1"},
					},
					LastMsg: &threadv1.HistoryMessage{SenderId: ""},
					Variables: &threadv1.ThreadVariables{
						Variables: map[string]*threadv1.VariableEntry{
							"empty":  {SetBy: ""},
							"valid":  {SetBy: "contact-2"},
							"repeat": {SetBy: "contact-1"},
						},
					},
				},
			},
			want: []string{"contact-1", "contact-2"},
		},
	}

	th := &thread{}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := th.collectUniqueContactsFromThread(tt.threads)

			slices.Sort(got)
			slices.Sort(tt.want)

			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("collectUniqueContactsFromThread() = %v, want %v", got, tt.want)
			}
		})
	}
}

type searchCallerIdentity struct {
	contactID string
}

func (i searchCallerIdentity) GetContactID() string      { return i.contactID }
func (i searchCallerIdentity) GetDomainID() int64        { return 1 }
func (i searchCallerIdentity) GetIssuer() string         { return "" }
func (i searchCallerIdentity) GetName() string           { return "" }
func (i searchCallerIdentity) GetChatName() string       { return "" }
func (i searchCallerIdentity) GetApplicationID() string  { return "" }
func (i searchCallerIdentity) GetVia() string            { return "" }
func (i searchCallerIdentity) GetViaPtr() *string        { return nil }
func (i searchCallerIdentity) HasPermission(string) bool { return false }

func Test_newSearchRequest_systemCall(t *testing.T) {
	tests := []struct {
		name       string
		systemCall bool
	}{
		{name: "caller without im_read_all searches own threads", systemCall: false},
		{name: "caller with im_read_all searches every domain thread", systemCall: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := newSearchRequest(&gtwthread.ThreadSearchRequest{Size: 10}, searchCallerIdentity{contactID: "agent-1"}, tt.systemCall)

			if got.SystemCall == nil || got.GetSystemCall() != tt.systemCall {
				t.Errorf("newSearchRequest().SystemCall = %v, want %v", got.SystemCall, tt.systemCall)
			}

			if got.GetSelfId() != "agent-1" {
				t.Errorf("newSearchRequest().SelfId = %q, want %q", got.GetSelfId(), "agent-1")
			}

			if !slices.Equal(got.GetDomainIds(), []int32{1}) {
				t.Errorf("newSearchRequest().DomainIds = %v, want [1]", got.GetDomainIds())
			}
		})
	}
}
