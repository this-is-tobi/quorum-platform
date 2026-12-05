package main

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func runIn(t *testing.T, dir string, now time.Time) (code int, out, errOut string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code = run([]string{"--dir", dir}, &stdout, &stderr, now)
	return code, stdout.String(), stderr.String()
}

func TestItWritesAPairForLocalhostThatItsAuthoritySigned(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "pki")
	now := time.Now()

	code, out, errOut := runIn(t, dir, now)

	if code != 0 || errOut != "" || !strings.Contains(out, "wrote") {
		t.Fatalf("exit %d, out %q, err %q, want 0 and a line that says it wrote", code, out, errOut)
	}
	pair, err := tls.LoadX509KeyPair(filepath.Join(dir, "tls.crt"), filepath.Join(dir, "tls.key"))
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	caPEM, err := os.ReadFile(filepath.Join(dir, "ca.crt"))
	if err != nil || !roots.AppendCertsFromPEM(caPEM) {
		t.Fatalf("ca.crt holds no certificate: %v", err)
	}
	for _, name := range []string{"localhost", "127.0.0.1", "::1"} {
		if _, err := leaf.Verify(x509.VerifyOptions{Roots: roots, DNSName: name, CurrentTime: now}); err != nil {
			t.Errorf("the pair does not verify for %s against the authority: %v", name, err)
		}
	}
	if info, err := os.Stat(filepath.Join(dir, "tls.key")); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("the key is %v (%v), want mode 0600", info, err)
	}
}

func TestItKeepsAPairThatHasTimeLeftAndWritesAnotherWhenItsEndIsNear(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	runIn(t, dir, now)
	first, err := os.ReadFile(filepath.Join(dir, "tls.crt"))
	if err != nil {
		t.Fatal(err)
	}

	code, out, _ := runIn(t, dir, now.Add(time.Hour))
	kept, _ := os.ReadFile(filepath.Join(dir, "tls.crt"))
	if code != 0 || !strings.Contains(out, "kept") || !bytes.Equal(first, kept) {
		t.Errorf("an hour later: exit %d, out %q, certificate changed %v, want it kept", code, out, !bytes.Equal(first, kept))
	}

	code, out, _ = runIn(t, dir, now.Add(lifetime-time.Hour))
	renewed, _ := os.ReadFile(filepath.Join(dir, "tls.crt"))
	if code != 0 || !strings.Contains(out, "wrote") || bytes.Equal(first, renewed) {
		t.Errorf("near its end: exit %d, out %q, certificate changed %v, want another written", code, out, !bytes.Equal(first, renewed))
	}
}

func TestItRefusesACommandLineWithNoDirectory(t *testing.T) {
	var stdout, stderr bytes.Buffer

	code := run(nil, &stdout, &stderr, time.Now())

	if code != 2 || !strings.Contains(stderr.String(), "usage: test-ca --dir") {
		t.Errorf("exit %d, stderr %q, want 2 and the usage", code, stderr.String())
	}
}
