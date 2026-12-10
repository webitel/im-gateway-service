package service

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	contactv1 "github.com/webitel/im-gateway-service/gen/go/contact/v1"
	threadv1 "github.com/webitel/im-gateway-service/gen/go/thread/v1"
	"github.com/webitel/im-gateway-service/internal/service/dto"
)

const (
	linkSourceID = "11111111-1111-1111-1111-111111111111"
	linkTargetID = "22222222-2222-2222-2222-222222222222"
)

// fakeLinkAuth stubs the im-account-service Account API; only LinkIdentity is used.
type fakeLinkAuth struct {
	accountAuthClient

	calls    []*dto.LinkIdentityRequest
	headers  []metadata.MD
	response func(req *dto.LinkIdentityRequest) (*dto.LinkIdentityResult, error)
}

func (f *fakeLinkAuth) LinkIdentity(ctx context.Context, in *dto.LinkIdentityRequest, _ ...grpc.CallOption) (*dto.LinkIdentityResult, error) {
	md, _ := metadata.FromOutgoingContext(ctx)

	f.calls = append(f.calls, in)
	f.headers = append(f.headers, md)

	return f.response(in)
}

type fakeLinkContacts struct {
	completed []*contactv1.CompleteContactLinkRequest
	headers   []metadata.MD
	err       error
}

func (f *fakeLinkContacts) SearchContact(_ context.Context, req *contactv1.SearchContactRequest) (*contactv1.ContactList, error) {
	list := make([]*contactv1.Contact, 0, len(req.GetIds()))
	for _, id := range req.GetIds() {
		list = append(list, &contactv1.Contact{Id: id, Type: "type-" + id})
	}

	return &contactv1.ContactList{Contacts: list}, nil
}

func (f *fakeLinkContacts) CompleteContactLink(ctx context.Context, req *contactv1.CompleteContactLinkRequest) (*contactv1.ContactLink, error) {
	md, _ := metadata.FromOutgoingContext(ctx)

	f.completed = append(f.completed, req)
	f.headers = append(f.headers, md)

	if f.err != nil {
		return nil, f.err
	}

	return &contactv1.ContactLink{
		SourceId: req.GetSourceId(),
		TargetId: linkTargetID,
		State:    contactv1.ContactLinkState_CONTACT_LINK_STATE_COMPLETED,
	}, nil
}

type fakeThreadMerger struct {
	calls   []*threadv1.MergeContactThreadsRequest
	headers []metadata.MD
	errs    []error // consumed per call; nil (or exhausted) means success
}

func (f *fakeThreadMerger) MergeContactThreads(ctx context.Context, req *threadv1.MergeContactThreadsRequest) (*threadv1.MergeContactThreadsResponse, error) {
	md, _ := metadata.FromOutgoingContext(ctx)

	f.calls = append(f.calls, req)
	f.headers = append(f.headers, md)

	if n := len(f.calls) - 1; n < len(f.errs) && f.errs[n] != nil {
		return nil, f.errs[n]
	}

	return &threadv1.MergeContactThreadsResponse{Results: []*threadv1.ThreadMergeResult{{SurvivorThreadId: "thread-1"}}}, nil
}

func linkResult(alreadyLinked, pending bool) *dto.LinkIdentityResult {
	return &dto.LinkIdentityResult{
		Authorization: &dto.Authorization{
			Dc:      7,
			Id:      "session-jwt",
			AppId:   "app-1",
			Contact: &dto.AuthContact{Dc: 7, Id: linkTargetID, Iss: "https://idp.example.com", Sub: "customer-1", Name: "Jane Doe"},
		},
		Source:        &dto.AuthContact{Dc: 7, Id: linkSourceID, Iss: "widget", Sub: "guest-1", App: "app-1"},
		Target:        &dto.AuthContact{Dc: 7, Id: linkTargetID, Iss: "https://idp.example.com", Sub: "customer-1", Name: "Jane Doe", App: "app-1"},
		AlreadyLinked: alreadyLinked,
		Pending:       pending,
	}
}

func newLinkService(a *fakeLinkAuth, c *fakeLinkContacts, th *fakeThreadMerger) *AccountService {
	return &AccountService{
		logger:        slog.New(slog.NewTextHandler(io.Discard, nil)),
		client:        a,
		contactClient: c,
		threadClient:  th,
	}
}

func linkHeaders() metadata.MD {
	return metadata.Pairs(
		"x-webitel-access", "customer.jwt",
		"x-webitel-client", "app-1",
		"x-webitel-device", "device-1",
		"user-agent", "widget/1.0",
	)
}

func TestLinkIdentity_Success(t *testing.T) {
	authFake := &fakeLinkAuth{response: func(*dto.LinkIdentityRequest) (*dto.LinkIdentityResult, error) {
		return linkResult(false, true), nil
	}}
	contacts := &fakeLinkContacts{}
	threads := &fakeThreadMerger{}
	s := newLinkService(authFake, contacts, threads)

	res, err := s.LinkIdentity(context.Background(), &dto.LinkIdentityRequest{
		GuestAccessToken: "im:guest-token",
		Headers:          linkHeaders(),
	})
	if err != nil {
		t.Fatalf("LinkIdentity: %v", err)
	}

	if len(authFake.calls) != 1 || authFake.calls[0].GuestAccessToken != "im:guest-token" {
		t.Fatalf("auth calls = %+v, want one with the guest token", authFake.calls)
	}

	md := authFake.headers[0]
	if got := md.Get("x-webitel-access"); len(got) != 1 || got[0] != "customer.jwt" {
		t.Errorf("forwarded access = %v, want customer JWT", got)
	}

	if got := md.Get(forwardedUserAgentHeader); len(got) != 1 || got[0] != "widget/1.0" {
		t.Errorf("forwarded user agent = %v", got)
	}

	if len(threads.calls) != 1 {
		t.Fatalf("merge calls = %d, want 1", len(threads.calls))
	}

	want := &threadv1.MergeContactThreadsRequest{
		DomainId:        7,
		SourceContactId: linkSourceID,
		TargetContactId: linkTargetID,
		SourceSub:       "guest-1",
		SourceIss:       "widget",
		TargetSub:       "customer-1",
		TargetIss:       "https://idp.example.com",
		TargetName:      "Jane Doe",
		AppId:           "app-1",
	}
	if got := threads.calls[0]; got.String() != want.String() {
		t.Errorf("merge request = %v, want %v", got, want)
	}

	if len(contacts.completed) != 1 || contacts.completed[0].GetSourceId() != linkSourceID || contacts.completed[0].GetDomainId() != 7 {
		t.Fatalf("complete calls = %v, want one for the source", contacts.completed)
	}

	if res.Pending || res.AlreadyLinked {
		t.Errorf("pending = %v, already_linked = %v, want both false", res.Pending, res.AlreadyLinked)
	}

	if res.Source.Type != "type-"+linkSourceID || res.Target.Type != "type-"+linkTargetID {
		t.Errorf("contact types = %q / %q, want enriched", res.Source.Type, res.Target.Type)
	}
}

// A failed thread hand-over is returned to the client; the retry with the JWT
// only (no guest token) resumes the pending link and completes it.
func TestLinkIdentity_ThreadFailureThenRetry(t *testing.T) {
	authFake := &fakeLinkAuth{response: func(req *dto.LinkIdentityRequest) (*dto.LinkIdentityResult, error) {
		if req.GuestAccessToken == "" {
			// Retry: account returns the pending link found by the JWT target.
			return linkResult(true, true), nil
		}

		return linkResult(false, true), nil
	}}
	contacts := &fakeLinkContacts{}
	mergeErr := status.Error(codes.Unavailable, "im-thread-service unavailable")
	threads := &fakeThreadMerger{errs: []error{mergeErr}}
	s := newLinkService(authFake, contacts, threads)

	_, err := s.LinkIdentity(context.Background(), &dto.LinkIdentityRequest{
		GuestAccessToken: "im:guest-token",
		Headers:          linkHeaders(),
	})
	if !errors.Is(err, mergeErr) {
		t.Fatalf("err = %v, want merge error", err)
	}

	if len(contacts.completed) != 0 {
		t.Fatalf("link completed after failed merge: %v", contacts.completed)
	}

	res, err := s.LinkIdentity(context.Background(), &dto.LinkIdentityRequest{Headers: linkHeaders()})
	if err != nil {
		t.Fatalf("retry: %v", err)
	}

	if len(authFake.calls) != 2 || authFake.calls[1].GuestAccessToken != "" {
		t.Fatalf("auth calls = %+v, want retry without guest token", authFake.calls)
	}

	if len(threads.calls) != 2 || len(contacts.completed) != 1 {
		t.Fatalf("merge calls = %d, complete calls = %d, want 2 and 1", len(threads.calls), len(contacts.completed))
	}

	if res.Pending {
		t.Error("pending = true after completed retry")
	}
}

// A contact step failure keeps the link pending as well.
func TestLinkIdentity_CompleteFailure(t *testing.T) {
	authFake := &fakeLinkAuth{response: func(*dto.LinkIdentityRequest) (*dto.LinkIdentityResult, error) {
		return linkResult(false, true), nil
	}}
	completeErr := status.Error(codes.Internal, "db down")
	s := newLinkService(authFake, &fakeLinkContacts{err: completeErr}, &fakeThreadMerger{})

	_, err := s.LinkIdentity(context.Background(), &dto.LinkIdentityRequest{
		GuestAccessToken: "im:guest-token",
		Headers:          linkHeaders(),
	})
	if !errors.Is(err, completeErr) {
		t.Fatalf("err = %v, want complete error", err)
	}
}

// A completed link presented again with a guest session (the guest came back
// with a new token and opened new threads) repeats the merge, but the contact
// link is not completed twice.
func TestLinkIdentity_AlreadyLinkedWithGuestSessionMergesAgain(t *testing.T) {
	authFake := &fakeLinkAuth{response: func(*dto.LinkIdentityRequest) (*dto.LinkIdentityResult, error) {
		return linkResult(true, false), nil
	}}
	contacts := &fakeLinkContacts{}
	threads := &fakeThreadMerger{}
	s := newLinkService(authFake, contacts, threads)

	res, err := s.LinkIdentity(context.Background(), &dto.LinkIdentityRequest{
		GuestAccessToken: "im:guest-token",
		Headers:          linkHeaders(),
	})
	if err != nil {
		t.Fatalf("LinkIdentity: %v", err)
	}

	if !res.AlreadyLinked || res.Pending {
		t.Errorf("already_linked = %v, pending = %v, want true/false", res.AlreadyLinked, res.Pending)
	}

	if len(threads.calls) != 1 || len(contacts.completed) != 0 {
		t.Errorf("merge calls = %d, complete calls = %d, want 1 and 0", len(threads.calls), len(contacts.completed))
	}
}

// An already completed link without a guest session is returned as is: no
// hand-over is repeated.
func TestLinkIdentity_AlreadyLinked(t *testing.T) {
	authFake := &fakeLinkAuth{response: func(*dto.LinkIdentityRequest) (*dto.LinkIdentityResult, error) {
		return linkResult(true, false), nil
	}}
	contacts := &fakeLinkContacts{}
	threads := &fakeThreadMerger{}
	s := newLinkService(authFake, contacts, threads)

	res, err := s.LinkIdentity(context.Background(), &dto.LinkIdentityRequest{
		Headers: linkHeaders(),
	})
	if err != nil {
		t.Fatalf("LinkIdentity: %v", err)
	}

	if !res.AlreadyLinked || res.Pending {
		t.Errorf("already_linked = %v, pending = %v, want true/false", res.AlreadyLinked, res.Pending)
	}

	if len(threads.calls) != 0 || len(contacts.completed) != 0 {
		t.Errorf("merge calls = %d, complete calls = %d, want none", len(threads.calls), len(contacts.completed))
	}

	if res.Target.Type != "type-"+linkTargetID {
		t.Errorf("target type = %q, want enriched", res.Target.Type)
	}
}

// The account error (identity_link disabled for the app) is passed through untouched.
func TestLinkIdentity_FlagDisabled(t *testing.T) {
	disabled := status.Error(codes.PermissionDenied, "identity link is disabled for the application")
	authFake := &fakeLinkAuth{response: func(*dto.LinkIdentityRequest) (*dto.LinkIdentityResult, error) {
		return nil, disabled
	}}
	contacts := &fakeLinkContacts{}
	threads := &fakeThreadMerger{}
	s := newLinkService(authFake, contacts, threads)

	_, err := s.LinkIdentity(context.Background(), &dto.LinkIdentityRequest{
		GuestAccessToken: "im:guest-token",
		Headers:          linkHeaders(),
	})
	if !errors.Is(err, disabled) {
		t.Fatalf("err = %v, want account error passed through", err)
	}

	if st, _ := status.FromError(err); st.Code() != codes.PermissionDenied {
		t.Errorf("code = %v, want PermissionDenied", st.Code())
	}

	if len(threads.calls) != 0 || len(contacts.completed) != 0 {
		t.Errorf("merge calls = %d, complete calls = %d, want none", len(threads.calls), len(contacts.completed))
	}
}

func TestLinkIdentity_HeadersRequired(t *testing.T) {
	authFake := &fakeLinkAuth{}
	s := newLinkService(authFake, &fakeLinkContacts{}, &fakeThreadMerger{})

	if _, err := s.LinkIdentity(context.Background(), &dto.LinkIdentityRequest{GuestAccessToken: "im:guest-token"}); err == nil {
		t.Fatal("err = nil, want headers required")
	}

	if len(authFake.calls) != 0 {
		t.Fatalf("auth called without headers")
	}
}

// The end-user JWT claims and device the auth interceptor puts into the outgoing
// context must not reach the hand-over calls (they would land in system messages).
func TestLinkIdentity_HandOverWithoutCallerMetadata(t *testing.T) {
	authFake := &fakeLinkAuth{response: func(*dto.LinkIdentityRequest) (*dto.LinkIdentityResult, error) {
		return linkResult(false, true), nil
	}}
	contacts := &fakeLinkContacts{}
	threads := &fakeThreadMerger{}
	s := newLinkService(authFake, contacts, threads)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	ctx = metadata.AppendToOutgoingContext(ctx,
		"x-jwt-payload", `{"sub":"customer-1","email":"jane@example.com"}`,
		"x-webitel-device", "device-1",
	)

	if _, err := s.LinkIdentity(ctx, &dto.LinkIdentityRequest{
		GuestAccessToken: "im:guest-token",
		Headers:          linkHeaders(),
	}); err != nil {
		t.Fatalf("LinkIdentity: %v", err)
	}

	if len(threads.headers) != 1 || len(contacts.headers) != 1 {
		t.Fatalf("merge calls = %d, complete calls = %d, want 1 and 1", len(threads.headers), len(contacts.headers))
	}

	for name, md := range map[string]metadata.MD{"thread": threads.headers[0], "contact": contacts.headers[0]} {
		if len(md) != 0 {
			t.Errorf("%s call outgoing metadata = %v, want empty", name, md)
		}
	}
}
