package server

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"log/slog"
	"os"
	"sync"
	"time"

	"github.com/this-is-tobi/quorum-platform/internal/config"
)

// certificates is the TLS pair the app's port serves. cert-manager rotates the
// files in place, so it is read again when they change, looked for at most once
// a minute: a handshake costs no file read, and a new certificate is served within the minute.
// A pair that does not load, as when the certificate has arrived and its key has
// not, leaves the one that worked in place and is tried again at the next check.
type certificates struct {
	certFile, keyFile string
	now               func() time.Time
	logger            *slog.Logger

	mu              sync.Mutex
	current         *tls.Certificate
	certPEM, keyPEM []byte
	checked         time.Time
}

const recheckEvery = time.Minute

func loadCertificates(cfg config.Config, now func() time.Time, logger *slog.Logger) (*certificates, error) {
	c := &certificates{certFile: cfg.TLSCertFile, keyFile: cfg.TLSKeyFile, now: now, logger: logger}
	if err := c.load(); err != nil {
		return nil, err
	}
	c.checked = now()
	return c, nil
}

// load reads the pair and, when it differs from what is served, swaps it in.
func (c *certificates) load() error {
	certPEM, err := os.ReadFile(c.certFile)
	if err != nil {
		return config.Problem{Variable: "QUORUM_PLATFORM_TLS_CERT_FILE", What: err.Error(), Fix: "mount the certificate there, or correct the path"}
	}
	keyPEM, err := os.ReadFile(c.keyFile)
	if err != nil {
		return config.Problem{Variable: "QUORUM_PLATFORM_TLS_KEY_FILE", What: err.Error(), Fix: "mount the key there, or correct the path"}
	}
	if c.current != nil && bytes.Equal(certPEM, c.certPEM) && bytes.Equal(keyPEM, c.keyPEM) {
		return nil
	}
	pair, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return config.Problem{
			Variable: "QUORUM_PLATFORM_TLS_CERT_FILE",
			What:     "the certificate and the key in " + "QUORUM_PLATFORM_TLS_KEY_FILE" + " do not form a pair: " + err.Error(),
			Fix:      "give both files the certificate and the key it was issued for",
		}
	}
	c.current, c.certPEM, c.keyPEM = &pair, certPEM, keyPEM
	return nil
}

func (c *certificates) GetCertificate(*tls.ClientHelloInfo) (*tls.Certificate, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if now := c.now(); now.Sub(c.checked) >= recheckEvery {
		c.checked = now
		if err := c.load(); err != nil {
			c.logger.Warn("the TLS certificate was not reloaded: the one that worked is still served", "error", err.Error())
		}
	}
	return c.current, nil
}

func (c *certificates) leaf() *x509.Certificate {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.current.Leaf
}
