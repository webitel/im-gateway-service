package server

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"log/slog"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"go.uber.org/fx/fxtest"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"

	"github.com/webitel/webitel-go-kit/appconfig"
	"github.com/webitel/webitel-go-kit/infra/discovery"
	"github.com/webitel/webitel-go-kit/infra/health"
	"github.com/webitel/webitel-go-kit/pkg/errors"
	"github.com/webitel/webitel-go-kit/pkg/logging"

	"github.com/webitel/im-gateway-service/config"
	gatewayv1 "github.com/webitel/im-gateway-service/gen/go/gateway/v1"
	threadv1 "github.com/webitel/im-gateway-service/gen/go/thread/v1"
	webitel "github.com/webitel/im-gateway-service/infra/client"
	infratls "github.com/webitel/im-gateway-service/infra/tls"
)

type authorizerFunc func(context.Context) (context.Context, error)

func (f authorizerFunc) SetIdentity(ctx context.Context) (context.Context, error) { return f(ctx) }

func allow(ctx context.Context) (context.Context, error) { return ctx, nil }

type staticDiscovery struct {
	discovery.DiscoveryProvider

	endpoint string
}

func (d staticDiscovery) GetWatcher(ctx context.Context, name string) (discovery.Watcher, error) {
	instances := make(chan []*discovery.ServiceInstance, 1)
	instances <- []*discovery.ServiceInstance{{Id: "1", Name: name, Endpoints: []string{d.endpoint}}}

	return staticWatcher{done: ctx.Done(), instances: instances}, nil
}

type staticWatcher struct {
	done      <-chan struct{}
	instances chan []*discovery.ServiceInstance
}

func (w staticWatcher) Next() ([]*discovery.ServiceInstance, error) {
	select {
	case in := <-w.instances:
		return in, nil
	case <-w.done:
		return nil, context.Canceled
	}
}

func (staticWatcher) Stop() error { return nil }

type failingThread struct {
	threadv1.UnimplementedMessageServer

	err error
}

func (s failingThread) SendDocument(context.Context, *threadv1.SendDocumentRequest) (*threadv1.SendDocumentResponse, error) {
	return nil, s.err
}

type proxyMessage struct {
	gatewayv1.UnimplementedMessageServer

	thread *webitel.Client[threadv1.MessageClient]
}

func (s proxyMessage) SendDocument(ctx context.Context, _ *gatewayv1.SendDocumentRequest) (*gatewayv1.SendDocumentResponse, error) {
	return nil, s.thread.Execute(ctx, func(api threadv1.MessageClient) error {
		_, err := api.SendDocument(ctx, &threadv1.SendDocumentRequest{})

		return err
	})
}

type tokenAccount struct {
	gatewayv1.UnimplementedAccountServer
}

func (tokenAccount) Token(context.Context, *gatewayv1.TokenRequest) (*gatewayv1.Authorization, error) {
	return &gatewayv1.Authorization{}, nil
}

func startThread(t *testing.T, err error) *webitel.Client[threadv1.MessageClient] {
	t.Helper()

	l, lerr := net.Listen("tcp", "127.0.0.1:0")
	if lerr != nil {
		t.Fatalf("listen: %v", lerr)
	}

	s := grpc.NewServer()
	threadv1.RegisterMessageServer(s, failingThread{err: err})

	served := make(chan error, 1)

	go func() { served <- s.Serve(l) }()

	t.Cleanup(func() {
		s.Stop()

		if err := <-served; err != nil {
			t.Errorf("serve thread: %v", err)
		}
	})

	return dial(t, "im-thread-service", l.Addr().String(), nil, func(cc *grpc.ClientConn) threadv1.MessageClient {
		return threadv1.NewMessageClient(cc)
	})
}

func startGateway(t *testing.T, conn appconfig.GRPCConn, auther authorizerFunc, register func(grpc.ServiceRegistrar)) (string, *infratls.Config) {
	t.Helper()

	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("pick free port: %v", err)
	}

	cfg := &config.Config{}
	cfg.Service.Addr = l.Addr().String()
	cfg.Service.Connection = conn

	if err := l.Close(); err != nil {
		t.Fatalf("release free port: %v", err)
	}

	tlsConf := infratls.ProvideTLSConfig(cfg)
	lc := fxtest.NewLifecycle(t)

	srv, err := ProvideServer(cfg, logging.Bootstrap(), tlsConf, auther, health.New(health.Config{}, slog.Default()), lc)
	if err != nil {
		t.Fatalf("new server: %v", err)
	}

	register(srv)
	lc.RequireStart()
	t.Cleanup(func() { lc.RequireStop() })

	return cfg.Service.Addr, tlsConf
}

func dial[T any](t *testing.T, name, addr string, tlsConf *infratls.Config, factory func(*grpc.ClientConn) T) *webitel.Client[T] {
	t.Helper()

	c, err := webitel.New(slog.Default(), staticDiscovery{endpoint: "grpc://" + addr}, name, tlsConf, factory)
	if err != nil {
		t.Fatalf("dial %s: %v", name, err)
	}

	t.Cleanup(func() {
		if err := c.Close(); err != nil {
			t.Errorf("close %s client: %v", name, err)
		}
	})

	return c
}

func plainConn(t *testing.T, addr string) *grpc.ClientConn {
	t.Helper()

	cc, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("dial gateway: %v", err)
	}

	t.Cleanup(func() {
		if err := cc.Close(); err != nil {
			t.Errorf("close gateway connection: %v", err)
		}
	})

	return cc
}

func TestServer_DownstreamError(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		err        error
		wantCode   codes.Code
		wantHTTP   int
		wantDetail string
	}{
		{
			name: "bad request keeps its code and detail",
			err: status.Error(codes.InvalidArgument,
				`{"id":"api.process.bad_args","detail":"bad url","code":400,"status":"Bad Request"}`),
			wantCode:   codes.InvalidArgument,
			wantHTTP:   400,
			wantDetail: "bad url",
		},
		{
			name: "forbidden keeps its code and detail",
			err: status.Error(codes.PermissionDenied,
				`{"id":"api.process.unauthorized","detail":"foreign file","code":403,"status":"Forbidden"}`),
			wantCode:   codes.PermissionDenied,
			wantHTTP:   403,
			wantDetail: "foreign file",
		},
		{
			name: "internal hides its detail",
			err: status.Error(codes.Internal,
				`{"id":"api.process.internal","detail":"dial tcp 10.0.0.1","code":500,"status":"Internal Server Error"}`),
			wantCode:   codes.Internal,
			wantHTTP:   500,
			wantDetail: "internal error",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			thread := startThread(t, tt.err)
			addr, _ := startGateway(t, appconfig.GRPCConn{}, allow, func(s grpc.ServiceRegistrar) {
				gatewayv1.RegisterMessageServer(s, proxyMessage{thread: thread})
			})

			_, err := gatewayv1.NewMessageClient(plainConn(t, addr)).SendDocument(t.Context(), &gatewayv1.SendDocumentRequest{
				To: &gatewayv1.Peer{Kind: &gatewayv1.Peer_ThreadId{ThreadId: "01a0c3a3-8169-7e58-90ba-7905f4e2cb0d"}},
			})

			st := status.Convert(err)
			if st.Code() != tt.wantCode {
				t.Errorf("code = %v, want %v", st.Code(), tt.wantCode)
			}

			var body struct {
				Detail string `json:"detail"`
				Code   int    `json:"code"`
			}
			if err := json.Unmarshal([]byte(st.Message()), &body); err != nil {
				t.Fatalf("message is not JSON: %q", st.Message())
			}

			if body.Code != tt.wantHTTP || body.Detail != tt.wantDetail {
				t.Errorf("body = %+v, want code %d detail %q", body, tt.wantHTTP, tt.wantDetail)
			}
		})
	}
}

func TestServer_OnlyTokenIsPublic(t *testing.T) {
	t.Parallel()

	deny := func(context.Context) (context.Context, error) { return nil, errors.Unauthenticated("no identity") }

	addr, _ := startGateway(t, appconfig.GRPCConn{}, deny, func(s grpc.ServiceRegistrar) {
		gatewayv1.RegisterAccountServer(s, tokenAccount{})
	})
	account := gatewayv1.NewAccountClient(plainConn(t, addr))

	if _, err := account.Token(t.Context(), &gatewayv1.TokenRequest{}); status.Code(err) == codes.Unauthenticated {
		t.Errorf("Token requires auth: %v", err)
	}

	if _, err := account.Inspect(t.Context(), &gatewayv1.InspectRequest{}); status.Code(err) != codes.Unauthenticated {
		t.Errorf("Inspect code = %v, want Unauthenticated", status.Code(err))
	}
}

func TestServer_ClientCertificateReachesAuth(t *testing.T) {
	t.Parallel()

	const gatewayName = "im-gateway-service"

	peerCerts := make(chan int, 1)
	auther := func(ctx context.Context) (context.Context, error) {
		p, ok := peer.FromContext(ctx)
		if !ok {
			return nil, errors.Unauthenticated("no peer")
		}

		info, ok := p.AuthInfo.(credentials.TLSInfo)
		if !ok {
			return nil, errors.Unauthenticated("no TLS")
		}

		peerCerts <- len(info.State.PeerCertificates)

		return ctx, nil
	}

	certs := writeCerts(t, gatewayName)
	addr, tlsConf := startGateway(t, appconfig.GRPCConn{TLS: certs, VerifyCerts: true, Client: certs}, auther, func(s grpc.ServiceRegistrar) {
		gatewayv1.RegisterAccountServer(s, tokenAccount{})
	})

	account := dial(t, gatewayName, addr, tlsConf, func(cc *grpc.ClientConn) gatewayv1.AccountClient {
		return gatewayv1.NewAccountClient(cc)
	})

	if _, err := account.API().Inspect(t.Context(), &gatewayv1.InspectRequest{}); errors.Code(err) != codes.Unimplemented {
		t.Fatalf("Inspect error = %v, want Unimplemented from the handler", err)
	}

	if n := <-peerCerts; n != 1 {
		t.Errorf("peer certificates = %d, want 1", n)
	}
}

func writeCerts(t *testing.T, name string) appconfig.TLS {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}

	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: name},
		DNSNames:              []string{name},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth},
		IsCA:                  true,
		BasicConstraintsValid: true,
	}

	certDER, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("create certificate: %v", err)
	}

	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatalf("marshal key: %v", err)
	}

	dir := t.TempDir()
	write := func(file, blockType string, der []byte) string {
		path := filepath.Join(dir, file)
		if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: blockType, Bytes: der}), 0o600); err != nil {
			t.Fatalf("write %s: %v", file, err)
		}

		return path
	}

	cert := write("cert.pem", "CERTIFICATE", certDER)

	return appconfig.TLS{CA: cert, Cert: cert, Key: write("key.pem", "EC PRIVATE KEY", keyDER)}
}
