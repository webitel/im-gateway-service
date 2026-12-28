package tls

import (
	"crypto/tls"
	"crypto/x509"
	"os"

	"go.uber.org/fx"

	"github.com/webitel/webitel-go-kit/appconfig"
	"github.com/webitel/webitel-go-kit/infra/transport/grpcclient"
	"github.com/webitel/webitel-go-kit/infra/transport/grpcserver"

	"github.com/webitel/im-gateway-service/config"
)

var Module = fx.Module("tls",
	fx.Provide(
		ProvideTLSConfig,
	))

type Config struct {
	Client grpcclient.TLS
	Server grpcserver.TLS
}

func ProvideTLSConfig(cfg *config.Config) *Config {
	conn := cfg.Service.Connection
	if !conn.VerifyCerts {
		return &Config{}
	}

	return &Config{
		Client: grpcclient.TLS{
			Enabled: conn.Client.Cert != "" && conn.Client.Key != "",
			CA:      conn.Client.CA,
			Cert:    conn.Client.Cert,
			Key:     conn.Client.Key,
		},
		Server: grpcserver.TLS{
			Enabled:    conn.Cert != "" && conn.Key != "",
			CA:         conn.CA,
			Cert:       conn.Cert,
			Key:        conn.Key,
			ClientAuth: grpcserver.ClientCertVerifyIfGiven,
		},
	}
}

func Load(connConfig appconfig.TLS, authType tls.ClientAuthType) (*tls.Config, error) {
	if connConfig.Cert == "" || connConfig.Key == "" {
		return nil, nil //nolint:nilnil // nil config means TLS is disabled
	}

	cert, err := tls.LoadX509KeyPair(connConfig.Cert, connConfig.Key)
	if err != nil {
		return nil, err
	}

	tlsConf := &tls.Config{
		Certificates: []tls.Certificate{cert},
		ClientAuth:   authType,
	}

	if connConfig.CA != "" {
		caCert, err := os.ReadFile(connConfig.CA)
		if err != nil {
			return nil, err
		}

		caCertPool := x509.NewCertPool()
		caCertPool.AppendCertsFromPEM(caCert)

		tlsConf.ClientCAs = caCertPool
		tlsConf.RootCAs = caCertPool
	}

	return tlsConf, nil
}
