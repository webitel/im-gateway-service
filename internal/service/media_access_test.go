package service

import (
	"context"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	threadv1 "github.com/webitel/im-gateway-service/gen/go/thread/v1"
	"github.com/webitel/im-gateway-service/infra/auth"
	"github.com/webitel/im-gateway-service/internal/service/dto"
)

type mediaIdentity struct {
	stubIdentity

	readAll bool
}

func (m mediaIdentity) HasPermission(id string) bool {
	return m.readAll && id == auth.PermissionIMReadAll
}

type fileAccessFunc func(ctx context.Context, in *threadv1.CheckFileAccessRequest) (*threadv1.CheckFileAccessResponse, error)

func (f fileAccessFunc) CheckFileAccess(ctx context.Context, in *threadv1.CheckFileAccessRequest) (*threadv1.CheckFileAccessResponse, error) {
	return f(ctx, in)
}

func TestMediaService_Download_DeniedFileNeverReachesStorage(t *testing.T) {
	t.Parallel()

	const contactID = "11111111-1111-4111-8111-111111111111"

	tests := []struct {
		name    string
		readAll bool
	}{
		{name: "guest", readAll: false},
		{name: "operator with im_read_all", readAll: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var got *threadv1.CheckFileAccessRequest

			s := &MediaService{
				fileAccess: fileAccessFunc(func(_ context.Context, in *threadv1.CheckFileAccessRequest) (*threadv1.CheckFileAccessResponse, error) {
					got = in

					return nil, status.Error(codes.NotFound, "file not found")
				}),
			}

			identity := mediaIdentity{stubIdentity: stubIdentity{contactID: contactID, domainID: 7}, readAll: tt.readAll}
			ctx := context.WithValue(context.Background(), auth.AuthContextKey, auth.Identifier(identity))

			_, err := s.Download(ctx, &dto.MediaDownloadRequest{FileID: 42})
			if status.Code(err) != codes.NotFound {
				t.Fatalf("Download error = %v, want NotFound", err)
			}

			if got.GetFileId() != 42 || got.GetDomainId() != 7 || got.GetCallerId() != contactID || got.GetSystemCall() != tt.readAll {
				t.Fatalf("CheckFileAccess request = %v", got)
			}
		})
	}
}
