package platformtest

import (
	"io"
	"log/slog"
	"net/url"

	"github.com/this-is-tobi/quorum-platform/internal/config"
)

const (
	// LocalHost is the public host of LocalConfig, which the Host check of the local mode
	// admits with the loopback names that carry port 8080.
	LocalHost = "localhost:8080"
	// PublicHost is the public host of OIDCConfig and of a Platform.
	PublicHost = "platform.example.com"
	// ExampleIssuer is the identity provider OIDCConfig names: one the tests never reach, for the
	// settings that only say who it is. A Platform signs in through a provider of its own.
	ExampleIssuer = "https://keycloak.example.com/realms/example"
)

// LocalConfig is the local mode on its default address: the Host check admits the
// loopback names with port 8080.
func LocalConfig() config.Config {
	return config.Config{
		Listen:         "127.0.0.1:8080",
		InternalListen: "127.0.0.1:9090",
		PublicURL:      &url.URL{Scheme: "http", Host: LocalHost},
		Role:           "api",
		CSPReportOnly:  true,
	}
}

// OIDCConfig is the OIDC mode as a deployment runs it: on every address, opened at
// PublicHost over https, signing people in at ExampleIssuer.
func OIDCConfig() config.Config {
	cfg := LocalConfig()
	cfg.Listen = "0.0.0.0:8080"
	cfg.PublicURL = &url.URL{Scheme: "https", Host: PublicHost}
	cfg.OIDC = &config.OIDC{Issuer: ExampleIssuer}
	return cfg
}

// NewLogger is a logger that writes JSON records of every level to out.
func NewLogger(out io.Writer) *slog.Logger {
	return slog.New(slog.NewJSONHandler(out, &slog.HandlerOptions{Level: slog.LevelDebug}))
}
