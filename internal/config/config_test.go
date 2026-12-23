package config

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"maps"
	"math/big"
	"slices"
	"strings"
	"testing"
	"time"
)

func env(vars map[string]string) func(string) (string, bool) {
	return func(name string) (string, bool) {
		value, ok := vars[name]
		return value, ok
	}
}

func anyFile(string) error { return nil }

func noRead(path string) ([]byte, error) {
	return nil, errors.New("read " + path + ": this test reads no file")
}

// certificatePEM is a throwaway certificate, enough for the configuration to
// find a certificate in a file.
func certificatePEM(t *testing.T) []byte {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "platform.example.com"},
		DNSNames:     []string{"platform.example.com"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
}

// oidcEnv is the smallest environment of the OIDC mode: the issuer, the two
// files an issuer needs, and an address a pod listens on.
func oidcEnv(extra map[string]string) map[string]string {
	vars := map[string]string{
		"QUORUM_PLATFORM_LISTEN":                  "0.0.0.0:8080",
		"QUORUM_PLATFORM_PUBLIC_URL":              "https://platform.example.com",
		"QUORUM_PLATFORM_OIDC_ISSUER":             "https://keycloak.example.com/realms/example",
		"QUORUM_PLATFORM_OIDC_CLIENT_SECRET_FILE": "/run/secrets/client-secret",
		"QUORUM_PLATFORM_SESSION_KEY_FILE":        "/run/secrets/session-key",
	}
	for name, value := range extra {
		vars[name] = value
	}
	return vars
}

func problemsOf(variable string, problems []Problem) []Problem {
	var found []Problem
	for _, p := range problems {
		if p.Variable == variable {
			found = append(found, p)
		}
	}
	return found
}

func TestLoadReadsEveryVariableWithItsDefault(t *testing.T) {
	t.Run("an empty environment gives the defaults and the local mode", func(t *testing.T) {
		cfg, problems := Load(env(nil), anyFile, noRead)

		if len(problems) != 0 {
			t.Fatalf("problems %v, want none", problems)
		}
		if cfg.Listen != "127.0.0.1:8080" || cfg.InternalListen != "127.0.0.1:9090" {
			t.Errorf("listen %q and %q, want 127.0.0.1:8080 and 127.0.0.1:9090", cfg.Listen, cfg.InternalListen)
		}
		if got := cfg.PublicURL.String(); got != "http://localhost:8080" {
			t.Errorf("public URL %q, want http://localhost:8080", got)
		}
		if cfg.TLSCertFile != "" || cfg.TLSKeyFile != "" {
			t.Errorf("TLS pair %q and %q, want none", cfg.TLSCertFile, cfg.TLSKeyFile)
		}
		if cfg.Role != "api" {
			t.Errorf("role %q, want api", cfg.Role)
		}
		if cfg.Database != (Database{}) {
			t.Errorf("database %+v, want the empty one: libpq's PG variables", cfg.Database)
		}
		if cfg.DatabaseWait != time.Minute {
			t.Errorf("the database is awaited %s, want 1m", cfg.DatabaseWait)
		}
		if cfg.Organization != "default" {
			t.Errorf("organization %q, want default", cfg.Organization)
		}
		if cfg.OIDC != nil {
			t.Errorf("OIDC %+v, want nil: the local mode", cfg.OIDC)
		}
		if cfg.SessionIdle != time.Hour || cfg.SessionMax != 12*time.Hour {
			t.Errorf("sessions %s and %s, want 1h and 12h", cfg.SessionIdle, cfg.SessionMax)
		}
		if cfg.BootstrapAdmin != "" || cfg.LocalPublishedOnLoopback {
			t.Errorf("bootstrap admin %q and loopback word %v, want unset and false", cfg.BootstrapAdmin, cfg.LocalPublishedOnLoopback)
		}
		if cfg.MaxResultBytes != 16777216 {
			t.Errorf("result cap %d, want 16777216", cfg.MaxResultBytes)
		}
		if cfg.CSPReportOnly {
			t.Error("CSP report-only true, want false: the policy is enforced unless someone asks for it to be reported")
		}
		if !slices.Equal(cfg.CI.Issuers, []string{"https://token.actions.githubusercontent.com"}) {
			t.Errorf("CI issuers %v, want GitHub's alone", cfg.CI.Issuers)
		}
		if cfg.StorageEncrypted != nil {
			t.Errorf("storage encrypted %v, want unstated", *cfg.StorageEncrypted)
		}
		if cfg.LogFormat != "json" || cfg.LogLevel != "info" {
			t.Errorf("log %q at %q, want json at info", cfg.LogFormat, cfg.LogLevel)
		}
	})

	t.Run("every variable set is read", func(t *testing.T) {
		certificate := certificatePEM(t)
		read := func(path string) ([]byte, error) {
			if path == "/run/tls/tls.crt" || path == "/run/ca/ca.crt" {
				return certificate, nil
			}
			return nil, errors.New("read " + path + ": a secret is never read here")
		}
		cfg, problems := Load(env(oidcEnv(map[string]string{
			"QUORUM_PLATFORM_LISTEN":                      "0.0.0.0:8443",
			"QUORUM_PLATFORM_INTERNAL_LISTEN":             "0.0.0.0:9091",
			"QUORUM_PLATFORM_TLS_CERT_FILE":               "/run/tls/tls.crt",
			"QUORUM_PLATFORM_TLS_KEY_FILE":                "/run/tls/tls.key",
			"QUORUM_PLATFORM_ROLE":                        "api",
			"QUORUM_PLATFORM_DATABASE_URL":                "postgres://app@db.example.com:5432/quorum_platform?sslmode=verify-full",
			"QUORUM_PLATFORM_DATABASE_PASSWORD_FILE":      "/run/secrets/db-password",
			"QUORUM_PLATFORM_DATABASE_WAIT":               "90s",
			"QUORUM_PLATFORM_ORGANIZATION":                "acme",
			"QUORUM_PLATFORM_OIDC_CA_FILE":                "/run/ca/ca.crt",
			"QUORUM_PLATFORM_OIDC_CLIENT_ID":              "platform",
			"QUORUM_PLATFORM_OIDC_STEP_UP_ACR":            "urn:example:acr:passkey",
			"QUORUM_PLATFORM_SESSION_IDLE":                "30m",
			"QUORUM_PLATFORM_SESSION_MAX":                 "8h",
			"QUORUM_PLATFORM_BOOTSTRAP_ADMIN":             "subject-1",
			"QUORUM_PLATFORM_LOCAL_PUBLISHED_ON_LOOPBACK": "true",
			"QUORUM_PLATFORM_MAX_RESULT_BYTES":            "33554432",
			"QUORUM_PLATFORM_CI_ISSUERS":                  "https://ci.example.com, http://127.0.0.1:5556",
			"QUORUM_PLATFORM_CSP_REPORT_ONLY":             "true",
			"QUORUM_PLATFORM_STORAGE_ENCRYPTED":           "true",
			"QUORUM_PLATFORM_LOG_FORMAT":                  "text",
			"QUORUM_PLATFORM_LOG_LEVEL":                   "debug",
		})), anyFile, read)

		if len(problems) != 0 {
			t.Fatalf("problems %v, want none", problems)
		}
		if cfg.Listen != "0.0.0.0:8443" || cfg.InternalListen != "0.0.0.0:9091" {
			t.Errorf("listen %q and %q", cfg.Listen, cfg.InternalListen)
		}
		if got := cfg.PublicURL.String(); got != "https://platform.example.com" {
			t.Errorf("public URL %q", got)
		}
		if cfg.TLSCertFile != "/run/tls/tls.crt" || cfg.TLSKeyFile != "/run/tls/tls.key" {
			t.Errorf("TLS pair %q and %q", cfg.TLSCertFile, cfg.TLSKeyFile)
		}
		want := Database{URL: "postgres://app@db.example.com:5432/quorum_platform?sslmode=verify-full", PasswordFile: "/run/secrets/db-password"}
		if cfg.Database != want {
			t.Errorf("database %+v, want %+v", cfg.Database, want)
		}
		if cfg.DatabaseWait != 90*time.Second {
			t.Errorf("the database is awaited %s, want 1m30s", cfg.DatabaseWait)
		}
		if cfg.Organization != "acme" {
			t.Errorf("organization %q", cfg.Organization)
		}
		wantOIDC := OIDC{
			Issuer:           "https://keycloak.example.com/realms/example",
			CAFile:           "/run/ca/ca.crt",
			ClientID:         "platform",
			ClientSecretFile: "/run/secrets/client-secret",
			SessionKeyFile:   "/run/secrets/session-key",
			StepUpACR:        "urn:example:acr:passkey",
		}
		if cfg.OIDC == nil || *cfg.OIDC != wantOIDC {
			t.Errorf("OIDC %+v, want %+v", cfg.OIDC, wantOIDC)
		}
		if got := cfg.OIDC.IssuerHost(); got != "keycloak.example.com" {
			t.Errorf("issuer host %q, want keycloak.example.com", got)
		}
		if cfg.SessionIdle != 30*time.Minute || cfg.SessionMax != 8*time.Hour {
			t.Errorf("sessions %s and %s", cfg.SessionIdle, cfg.SessionMax)
		}
		if cfg.BootstrapAdmin != "subject-1" || !cfg.LocalPublishedOnLoopback {
			t.Errorf("bootstrap admin %q, loopback word %v", cfg.BootstrapAdmin, cfg.LocalPublishedOnLoopback)
		}
		if cfg.MaxResultBytes != 33554432 || !cfg.CSPReportOnly {
			t.Errorf("result cap %d, report-only %v", cfg.MaxResultBytes, cfg.CSPReportOnly)
		}
		if want := []string{"https://ci.example.com", "http://127.0.0.1:5556"}; !slices.Equal(cfg.CI.Issuers, want) {
			t.Errorf("CI issuers %v, want %v, in the order written and with the white space around each gone", cfg.CI.Issuers, want)
		}
		if cfg.StorageEncrypted == nil || !*cfg.StorageEncrypted {
			t.Errorf("storage encrypted %v, want true", cfg.StorageEncrypted)
		}
		if cfg.LogFormat != "text" || cfg.LogLevel != "debug" {
			t.Errorf("log %q at %q", cfg.LogFormat, cfg.LogLevel)
		}
	})
}

// The docs' tests read Variables and Refused to say which names a page may use, so the two
// lists are held to what Load does and never kept beside it by hand: every name the loader
// asks its environment for is in one of them, and each of them is asked for.
func TestVariablesAndRefusedAreEveryNameLoadAsksFor(t *testing.T) {
	asked := map[string]bool{}
	recording := func(vars map[string]string) func(string) (string, bool) {
		return func(name string) (string, bool) {
			asked[name] = true
			value, ok := vars[name]
			return value, ok
		}
	}
	certificate := certificatePEM(t)
	read := func(string) ([]byte, error) { return certificate, nil }

	// The local mode reaches the branches an issuer does not, and the OIDC mode with every
	// optional group set reaches the rest.
	Load(recording(nil), anyFile, noRead)
	Load(recording(oidcEnv(map[string]string{
		"QUORUM_PLATFORM_TLS_CERT_FILE":          "/run/tls/tls.crt",
		"QUORUM_PLATFORM_TLS_KEY_FILE":           "/run/tls/tls.key",
		"QUORUM_PLATFORM_DATABASE_URL":           "postgres://app@db.example.com:5432/quorum_platform",
		"QUORUM_PLATFORM_DATABASE_PASSWORD_FILE": "/run/secrets/db-password",
		"QUORUM_PLATFORM_OIDC_CA_FILE":           "/run/ca/ca.crt",
		"QUORUM_PLATFORM_OIDC_CLIENT_ID":         "platform",
		"QUORUM_PLATFORM_STORAGE_ENCRYPTED":      "true",
	})), anyFile, read)
	LoadMigrator(recording(nil), anyFile)

	listed := map[string]bool{}
	for _, name := range slices.Concat(Variables(), Refused()) {
		if listed[name] {
			t.Errorf("%s is listed twice", name)
		}
		listed[name] = true
	}
	for name := range asked {
		if !listed[name] {
			t.Errorf("Load asks for %s, which neither Variables nor Refused lists", name)
		}
	}
	for name := range listed {
		if !asked[name] {
			t.Errorf("%s is listed, and Load never asks for it", name)
		}
	}
	for _, name := range Variables() {
		if !strings.HasPrefix(name, "QUORUM_PLATFORM_") {
			t.Errorf("%s is a variable of the platform and does not begin QUORUM_PLATFORM_", name)
		}
	}
}

// A name Refused lists is one the platform reads to say no: set to anything, it is a problem
// of its own, which no setting is.
func TestEveryVariableRefusedIsRefusedAsASecretInTheEnvironment(t *testing.T) {
	for _, name := range Refused() {
		_, problems := Load(env(map[string]string{name: "x"}), anyFile, noRead)
		found := false
		for _, p := range problemsOf(name, problems) {
			found = found || strings.Contains(p.What, "secret in the environment")
		}
		if !found {
			t.Errorf("%s is set and is not refused as a secret in the environment: %v", name, problems)
		}
	}
}

func TestLoadListsEveryProblemAtOnce(t *testing.T) {
	_, problems := Load(env(map[string]string{
		"QUORUM_PLATFORM_MAX_RESULT_BYTES": "lots",
		"QUORUM_PLATFORM_LISTEN":           "nonsense",
		"QUORUM_PLATFORM_SESSION_IDLE":     "soon",
	}), anyFile, noRead)

	want := []string{"QUORUM_PLATFORM_LISTEN", "QUORUM_PLATFORM_SESSION_IDLE", "QUORUM_PLATFORM_MAX_RESULT_BYTES"}
	if len(problems) != len(want) {
		t.Fatalf("problems %v, want one for each of %v", problems, want)
	}
	for i, p := range problems {
		if p.Variable != want[i] {
			t.Errorf("problem %d is for %s, want %s: the table's order", i, p.Variable, want[i])
		}
		if p.What == "" || p.Fix == "" {
			t.Errorf("problem %d, %+v, names no cause or no fix", i, p)
		}
		if got := p.String(); got != p.Variable+": "+p.What+": "+p.Fix {
			t.Errorf("problem %d reads %q, want <Variable>: <What>: <Fix>", i, got)
		}
	}
}

func TestLoadRefusesASecretInTheEnvironment(t *testing.T) {
	const secret = "hunter2-the-secret"
	cases := []struct {
		name string
		vars map[string]string
		want string
	}{
		{
			name: "the client secret",
			vars: map[string]string{"QUORUM_PLATFORM_OIDC_CLIENT_SECRET": secret},
			want: "QUORUM_PLATFORM_OIDC_CLIENT_SECRET: a secret in the environment reaches every child process and /proc: " +
				"set QUORUM_PLATFORM_OIDC_CLIENT_SECRET_FILE to a file that holds it",
		},
		{
			name: "the session key",
			vars: map[string]string{"QUORUM_PLATFORM_SESSION_KEY": secret},
			want: "QUORUM_PLATFORM_SESSION_KEY: a secret in the environment reaches every child process and /proc: " +
				"set QUORUM_PLATFORM_SESSION_KEY_FILE to a file that holds it",
		},
		{
			name: "a password inside the database URL",
			vars: map[string]string{"QUORUM_PLATFORM_DATABASE_URL": "postgres://app:" + secret + "@db.example.com/quorum_platform"},
			want: "QUORUM_PLATFORM_DATABASE_URL: a password in the URL is a secret in the environment, which reaches " +
				"every child process and /proc: remove it and set QUORUM_PLATFORM_DATABASE_PASSWORD_FILE to a file that holds it",
		},
		{
			name: "a password in the database URL's query",
			vars: map[string]string{"QUORUM_PLATFORM_DATABASE_URL": "postgres://app@db.example.com/quorum_platform?password=" + secret},
			want: "QUORUM_PLATFORM_DATABASE_URL: a password in the URL is a secret in the environment, which reaches " +
				"every child process and /proc: remove it and set QUORUM_PLATFORM_DATABASE_PASSWORD_FILE to a file that holds it",
		},
		{
			name: "a password in a key and value connection string",
			vars: map[string]string{"QUORUM_PLATFORM_DATABASE_URL": "host=db.example.com dbname=quorum_platform password=" + secret},
			want: "QUORUM_PLATFORM_DATABASE_URL: a password in the URL is a secret in the environment, which reaches " +
				"every child process and /proc: remove it and set QUORUM_PLATFORM_DATABASE_PASSWORD_FILE to a file that holds it",
		},
		{
			name: "libpq's sslpassword in the database URL's query",
			vars: map[string]string{"QUORUM_PLATFORM_DATABASE_URL": "postgres://app@db.example.com/quorum_platform?sslmode=verify-full&sslpassword=" + secret},
			want: "QUORUM_PLATFORM_DATABASE_URL: an sslpassword in the URL is a secret in the environment, which reaches " +
				"every child process and /proc: remove it: this release reads no client key's passphrase",
		},
		{
			name: "libpq's sslpassword, however its key is cased",
			vars: map[string]string{"QUORUM_PLATFORM_DATABASE_URL": "postgres://app@db.example.com/quorum_platform?SSLPassword=" + secret},
			want: "QUORUM_PLATFORM_DATABASE_URL: an sslpassword in the URL is a secret in the environment, which reaches " +
				"every child process and /proc: remove it: this release reads no client key's passphrase",
		},
		{
			name: "libpq's sslpassword in a key and value connection string",
			vars: map[string]string{"QUORUM_PLATFORM_DATABASE_URL": "host=db.example.com dbname=quorum_platform sslpassword=" + secret},
			want: "QUORUM_PLATFORM_DATABASE_URL: an sslpassword in the URL is a secret in the environment, which reaches " +
				"every child process and /proc: remove it: this release reads no client key's passphrase",
		},
		{
			name: "libpq's sslpassword with spaces round its equals sign",
			vars: map[string]string{"QUORUM_PLATFORM_DATABASE_URL": "sslpassword = " + secret + " host=db.example.com"},
			want: "QUORUM_PLATFORM_DATABASE_URL: an sslpassword in the URL is a secret in the environment, which reaches " +
				"every child process and /proc: remove it: this release reads no client key's passphrase",
		},
		{
			name: "PGPASSWORD",
			vars: map[string]string{"PGPASSWORD": secret},
			want: "PGPASSWORD: a secret in the environment reaches every child process and /proc: " +
				"set QUORUM_PLATFORM_DATABASE_PASSWORD_FILE to a file that holds it",
		},
		{
			name: "PGSSLPASSWORD",
			vars: map[string]string{"PGSSLPASSWORD": secret},
			want: "PGSSLPASSWORD: a secret in the environment reaches every child process and /proc: " +
				"remove it: this release reads no client key's passphrase",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, problems := Load(env(tc.vars), anyFile, noRead)

			if len(problems) != 1 || problems[0].String() != tc.want {
				t.Fatalf("problems %v, want exactly %q", problems, tc.want)
			}
			if strings.Contains(problems[0].String(), secret) {
				t.Errorf("the refusal repeats the secret: %q", problems[0].String())
			}
		})
	}

	t.Run("a database URL without a password is accepted", func(t *testing.T) {
		cfg, problems := Load(env(map[string]string{
			"QUORUM_PLATFORM_DATABASE_URL": "postgres://app@db.example.com:5432/quorum_platform?sslmode=verify-full",
		}), anyFile, noRead)

		if len(problems) != 0 {
			t.Fatalf("problems %v, want none", problems)
		}
		if cfg.Database.URL == "" {
			t.Error("the URL is not kept")
		}
	})

	t.Run("a password and an sslpassword are each refused, with the fix that is theirs", func(t *testing.T) {
		_, problems := Load(env(map[string]string{
			"QUORUM_PLATFORM_DATABASE_URL": "host=db.example.com sslpassword=" + secret + " password=" + secret,
		}), anyFile, noRead)

		want := []string{
			"QUORUM_PLATFORM_DATABASE_URL: a password in the URL is a secret in the environment, which reaches " +
				"every child process and /proc: remove it and set QUORUM_PLATFORM_DATABASE_PASSWORD_FILE to a file that holds it",
			"QUORUM_PLATFORM_DATABASE_URL: an sslpassword in the URL is a secret in the environment, which reaches " +
				"every child process and /proc: remove it: this release reads no client key's passphrase",
		}
		if len(problems) != len(want) || problems[0].String() != want[0] || problems[1].String() != want[1] {
			t.Fatalf("problems %v, want exactly %q", problems, want)
		}
		for _, p := range problems {
			if strings.Contains(p.String(), secret) {
				t.Errorf("the refusal repeats the secret: %q", p)
			}
		}
	})

	t.Run("settings that name a file, never a secret, are accepted", func(t *testing.T) {
		for _, url := range []string{
			"postgres://app@db.example.com/quorum_platform?sslrootcert=/run/ca/ca.crt&sslkey=/run/tls/client.key",
			"host=db.example.com dbname=quorum_platform sslrootcert=/run/ca/ca.crt passfile=/run/secrets/pgpass",
		} {
			_, problems := Load(env(map[string]string{"QUORUM_PLATFORM_DATABASE_URL": url}), anyFile, noRead)

			if len(problems) != 0 {
				t.Errorf("%q: problems %v, want none", url, problems)
			}
		}
	})
}

func TestLoadRefusesAPublicURLThatIsNotHTTPSOffLoopback(t *testing.T) {
	cases := []struct {
		name   string
		vars   map[string]string
		wantOK bool
		want   string
	}{
		{name: "https on a domain", vars: oidcEnv(nil), wantOK: true},
		{name: "http on a domain", vars: oidcEnv(map[string]string{"QUORUM_PLATFORM_PUBLIC_URL": "http://platform.example.com"}), want: "https"},
		{name: "http on localhost", vars: map[string]string{"QUORUM_PLATFORM_PUBLIC_URL": "http://localhost:8080"}, wantOK: true},
		{name: "http on 127.0.0.1", vars: map[string]string{"QUORUM_PLATFORM_PUBLIC_URL": "http://127.0.0.1:9000"}, wantOK: true},
		{name: "http on ::1", vars: map[string]string{"QUORUM_PLATFORM_PUBLIC_URL": "http://[::1]:8080"}, wantOK: true},
		{name: "another scheme", vars: oidcEnv(map[string]string{"QUORUM_PLATFORM_PUBLIC_URL": "ftp://platform.example.com"}), want: "https"},
		{name: "credentials", vars: oidcEnv(map[string]string{"QUORUM_PLATFORM_PUBLIC_URL": "https://admin:pw-123@platform.example.com"}), want: "credentials"},
		{name: "a path", vars: oidcEnv(map[string]string{"QUORUM_PLATFORM_PUBLIC_URL": "https://platform.example.com/app"}), want: "origin"},
		{name: "unset off loopback", vars: func() map[string]string {
			vars := oidcEnv(nil)
			delete(vars, "QUORUM_PLATFORM_PUBLIC_URL")
			return vars
		}(), want: "0.0.0.0:8080"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg, problems := Load(env(tc.vars), anyFile, noRead)

			found := problemsOf("QUORUM_PLATFORM_PUBLIC_URL", problems)
			if tc.wantOK {
				if len(problems) != 0 {
					t.Fatalf("problems %v, want none", problems)
				}
				if cfg.PublicURL == nil {
					t.Fatal("no public URL kept")
				}
				return
			}
			if len(problems) != 1 || len(found) != 1 {
				t.Fatalf("problems %v, want exactly one, for the public URL", problems)
			}
			if !strings.Contains(found[0].String(), tc.want) {
				t.Errorf("refusal %q does not say %q", found[0], tc.want)
			}
			if strings.Contains(found[0].String(), "pw-123") {
				t.Errorf("the refusal repeats the credentials: %q", found[0])
			}
		})
	}
}

// With an issuer, the sign-in's cookies are __Host- and Secure, which a browser may
// drop on http, on the loopback too: WebKit does, and the sign-in then fails as if it
// had expired. So the public URL is https there, and the http default is none.
func TestLoadRefusesAnHTTPPublicURLWithAnIssuer(t *testing.T) {
	const fix = ", since the sign-in's cookies need https"
	unset := func(listen string) map[string]string {
		vars := oidcEnv(map[string]string{"QUORUM_PLATFORM_LISTEN": listen})
		delete(vars, "QUORUM_PLATFORM_PUBLIC_URL")
		return vars
	}
	cases := []struct {
		name string
		vars map[string]string
		// want is the one problem, "" for none.
		want string
	}{
		{
			name: "http on localhost",
			vars: oidcEnv(map[string]string{"QUORUM_PLATFORM_LISTEN": "127.0.0.1:8443", "QUORUM_PLATFORM_PUBLIC_URL": "http://localhost:8443"}),
			want: "QUORUM_PLATFORM_PUBLIC_URL: is http://localhost:8443, and the OIDC sign-in's cookies are Secure, which a browser may drop on http, " +
				"on the loopback too: set QUORUM_PLATFORM_PUBLIC_URL to https://localhost:8443" + fix,
		},
		{
			name: "http on 127.0.0.1",
			vars: oidcEnv(map[string]string{"QUORUM_PLATFORM_LISTEN": "127.0.0.1:8443", "QUORUM_PLATFORM_PUBLIC_URL": "http://127.0.0.1:8443"}),
			want: "QUORUM_PLATFORM_PUBLIC_URL: is http://127.0.0.1:8443, and the OIDC sign-in's cookies are Secure, which a browser may drop on http, " +
				"on the loopback too: set QUORUM_PLATFORM_PUBLIC_URL to https://127.0.0.1:8443" + fix,
		},
		{
			name: "unset on a loopback address, whose default is http",
			vars: unset("127.0.0.1:9000"),
			want: "QUORUM_PLATFORM_PUBLIC_URL: is unset, and its default, http://localhost:9000, is http, where a browser may drop " +
				"the OIDC sign-in's Secure cookies, on the loopback too: set QUORUM_PLATFORM_PUBLIC_URL to https://localhost:9000" + fix,
		},
		{
			name: "https on localhost",
			vars: oidcEnv(map[string]string{"QUORUM_PLATFORM_LISTEN": "127.0.0.1:8443", "QUORUM_PLATFORM_PUBLIC_URL": "https://localhost:8443"}),
		},
		{
			name: "http on localhost with no issuer, the local mode's",
			vars: map[string]string{"QUORUM_PLATFORM_PUBLIC_URL": "http://localhost:8080"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg, problems := Load(env(tc.vars), anyFile, noRead)

			if tc.want == "" {
				if len(problems) != 0 || cfg.PublicURL == nil {
					t.Fatalf("problems %v and the public URL %v, want none and the URL kept", problems, cfg.PublicURL)
				}
				return
			}
			if len(problems) != 1 || problems[0].String() != tc.want {
				t.Fatalf("problems %v, want exactly %q", problems, tc.want)
			}
		})
	}
}

// The local sign-in answers on the three loopback names alone, so a public URL
// off them would load and then see every request refused as the wrong host.
func TestLoadRefusesAPublicURLOffLoopbackWithNoIssuer(t *testing.T) {
	const fix = ": set an OIDC issuer, or set it to http://localhost:8080"
	cases := []struct {
		name   string
		vars   map[string]string
		wantOK bool
		want   string
	}{
		{
			name: "https on a domain",
			vars: map[string]string{"QUORUM_PLATFORM_PUBLIC_URL": "https://platform.example.com"},
			want: "QUORUM_PLATFORM_PUBLIC_URL: is https://platform.example.com, which is no loopback name, and the local sign-in " +
				"answers on localhost, 127.0.0.1 and [::1] alone" + fix,
		},
		{
			name: "http on a domain",
			vars: map[string]string{"QUORUM_PLATFORM_PUBLIC_URL": "http://platform.example.com"},
			want: "QUORUM_PLATFORM_PUBLIC_URL: is http://platform.example.com, which is no loopback name, and the local sign-in " +
				"answers on localhost, 127.0.0.1 and [::1] alone" + fix,
		},
		{
			name: "a loopback address that is none of the three names",
			vars: map[string]string{"QUORUM_PLATFORM_PUBLIC_URL": "http://127.0.0.2:8080"},
			want: "QUORUM_PLATFORM_PUBLIC_URL: is http://127.0.0.2:8080, which is no loopback name, and the local sign-in " +
				"answers on localhost, 127.0.0.1 and [::1] alone" + fix,
		},
		{name: "https on localhost", vars: map[string]string{"QUORUM_PLATFORM_PUBLIC_URL": "https://localhost:8443"}, wantOK: true},
		{name: "http on LOCALHOST", vars: map[string]string{"QUORUM_PLATFORM_PUBLIC_URL": "http://LOCALHOST:8080"}, wantOK: true},
		{name: "http on 127.0.0.1", vars: map[string]string{"QUORUM_PLATFORM_PUBLIC_URL": "http://127.0.0.1:8080"}, wantOK: true},
		{name: "http on ::1", vars: map[string]string{"QUORUM_PLATFORM_PUBLIC_URL": "http://[::1]:8080"}, wantOK: true},
		{name: "a domain with an issuer", vars: oidcEnv(nil), wantOK: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, problems := Load(env(tc.vars), anyFile, noRead)

			if tc.wantOK {
				if len(problems) != 0 {
					t.Fatalf("problems %v, want none", problems)
				}
				return
			}
			if len(problems) != 1 || problems[0].String() != tc.want {
				t.Fatalf("problems %v, want exactly %q", problems, tc.want)
			}
		})
	}

	t.Run("the fix names the port the platform listens on", func(t *testing.T) {
		_, problems := Load(env(map[string]string{
			"QUORUM_PLATFORM_LISTEN":     "127.0.0.1:9000",
			"QUORUM_PLATFORM_PUBLIC_URL": "https://platform.example.com",
		}), anyFile, noRead)

		if len(problems) != 1 || !strings.HasSuffix(problems[0].String(), ": set an OIDC issuer, or set it to http://localhost:9000") {
			t.Errorf("problems %v, want the fix to name http://localhost:9000", problems)
		}
	})
}

// The server's Host check admits LocalNames, so each is a public URL the local mode
// may be given, and nothing else is.
func TestLocalNamesAreTheThreeTheLocalModeAnswersOn(t *testing.T) {
	want := []string{"localhost", "127.0.0.1", "[::1]"}
	if got := LocalNames(); !slices.Equal(got, want) {
		t.Fatalf("LocalNames() = %v, want %v", got, want)
	}
	for _, name := range LocalNames() {
		_, problems := Load(env(map[string]string{"QUORUM_PLATFORM_PUBLIC_URL": "http://" + name + ":8080"}), anyFile, noRead)

		if len(problems) != 0 {
			t.Errorf("a public URL on %s: problems %v, want none", name, problems)
		}
	}
	// A caller that changes what it was given changes nothing of the list.
	LocalNames()[0] = "evil.example"
	if got := LocalNames(); !slices.Equal(got, want) {
		t.Errorf("LocalNames() = %v after a caller changed its result, want %v", got, want)
	}
}

// The loopback hosts are the local names, as a URL's Hostname gives them, and every
// other address the configuration reads as the loopback; nothing else is.
func TestLoopbackHostIsEveryLocalNameAndNoOtherHost(t *testing.T) {
	for _, name := range LocalNames() {
		host := strings.Trim(name, "[]")
		if !LoopbackHost(host) || !LoopbackHost(strings.ToUpper(host)) {
			t.Errorf("LoopbackHost(%q) is false, want true: it is one of the local names", host)
		}
	}
	for host, want := range map[string]bool{
		"127.0.0.2": true, "127.1.2.3": true,
		"platform.example.com": false, "localhost.example.com": false, "10.0.0.1": false, "::": false, "": false,
	} {
		if got := LoopbackHost(host); got != want {
			t.Errorf("LoopbackHost(%q) = %v, want %v", host, got, want)
		}
	}
}

func TestLoadBoundsTheSessionsAndTheCap(t *testing.T) {
	cases := []struct {
		name     string
		variable string
		value    string
		also     map[string]string
		wantOK   bool
		wantSays []string
	}{
		{name: "wait 0", variable: "QUORUM_PLATFORM_DATABASE_WAIT", value: "0", wantOK: true},
		{name: "wait 10m", variable: "QUORUM_PLATFORM_DATABASE_WAIT", value: "10m", wantOK: true},
		{name: "wait 10m1s", variable: "QUORUM_PLATFORM_DATABASE_WAIT", value: "10m1s", wantSays: []string{"0", "10m"}},
		{name: "wait less than none", variable: "QUORUM_PLATFORM_DATABASE_WAIT", value: "-1s", wantSays: []string{"0", "10m"}},
		{name: "wait 60, with no unit", variable: "QUORUM_PLATFORM_DATABASE_WAIT", value: "60", wantSays: []string{"0", "10m"}},
		{name: "idle 4m", variable: "QUORUM_PLATFORM_SESSION_IDLE", value: "4m", wantSays: []string{"5m", "24h"}},
		{name: "idle 25h", variable: "QUORUM_PLATFORM_SESSION_IDLE", value: "25h", wantSays: []string{"5m", "24h"}},
		{name: "idle 5m", variable: "QUORUM_PLATFORM_SESSION_IDLE", value: "5m", wantOK: true},
		{name: "idle 12h under the default max", variable: "QUORUM_PLATFORM_SESSION_IDLE", value: "12h", wantOK: true},
		// The idle time is longer than the default max, which nobody set: the session
		// would end at its max before it could ever be idle that long.
		{name: "idle 24h above the default max", variable: "QUORUM_PLATFORM_SESSION_IDLE", value: "24h",
			wantSays: []string{"24h", "12h", "QUORUM_PLATFORM_SESSION_MAX"}},
		{name: "idle 24h with a max of 24h", variable: "QUORUM_PLATFORM_SESSION_IDLE", value: "24h",
			also: map[string]string{"QUORUM_PLATFORM_SESSION_MAX": "24h"}, wantOK: true},
		{name: "a max under the idle", variable: "QUORUM_PLATFORM_SESSION_MAX", value: "30m", wantSays: []string{"1h", "168h"}},
		{name: "a max over 7 days", variable: "QUORUM_PLATFORM_SESSION_MAX", value: "169h", wantSays: []string{"1h", "168h"}},
		{name: "a max of 7 days", variable: "QUORUM_PLATFORM_SESSION_MAX", value: "168h", wantOK: true},
		{name: "a max equal to the idle", variable: "QUORUM_PLATFORM_SESSION_MAX", value: "1h", wantOK: true},
		{name: "a cap of 1048575", variable: "QUORUM_PLATFORM_MAX_RESULT_BYTES", value: "1048575", wantSays: []string{"1048576", "268435456"}},
		{name: "a cap of 268435457", variable: "QUORUM_PLATFORM_MAX_RESULT_BYTES", value: "268435457", wantSays: []string{"1048576", "268435456"}},
		{name: "a cap of 1 MiB", variable: "QUORUM_PLATFORM_MAX_RESULT_BYTES", value: "1048576", wantOK: true},
		{name: "a cap of 256 MiB", variable: "QUORUM_PLATFORM_MAX_RESULT_BYTES", value: "268435456", wantOK: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			vars := map[string]string{tc.variable: tc.value}
			maps.Copy(vars, tc.also)
			_, problems := Load(env(vars), anyFile, noRead)

			if tc.wantOK {
				if len(problems) != 0 {
					t.Fatalf("problems %v, want none", problems)
				}
				return
			}
			if len(problems) != 1 || problems[0].Variable != tc.variable {
				t.Fatalf("problems %v, want exactly one, for %s", problems, tc.variable)
			}
			for _, bound := range tc.wantSays {
				if !strings.Contains(problems[0].String(), bound) {
					t.Errorf("refusal %q does not name the bound %s", problems[0], bound)
				}
			}
		})
	}
}

func TestLoadRefusesATLSCertificateWithoutItsKeyAndTheReverse(t *testing.T) {
	certificate := certificatePEM(t)
	read := func(string) ([]byte, error) { return certificate, nil }

	cases := []struct {
		name         string
		vars         map[string]string
		wantVariable string
	}{
		{name: "the certificate alone", vars: map[string]string{"QUORUM_PLATFORM_TLS_CERT_FILE": "/run/tls/tls.crt"}, wantVariable: "QUORUM_PLATFORM_TLS_KEY_FILE"},
		{name: "the key alone", vars: map[string]string{"QUORUM_PLATFORM_TLS_KEY_FILE": "/run/tls/tls.key"}, wantVariable: "QUORUM_PLATFORM_TLS_CERT_FILE"},
		{name: "both", vars: map[string]string{
			"QUORUM_PLATFORM_TLS_CERT_FILE": "/run/tls/tls.crt",
			"QUORUM_PLATFORM_TLS_KEY_FILE":  "/run/tls/tls.key",
		}},
		{name: "neither", vars: nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg, problems := Load(env(tc.vars), anyFile, read)

			if tc.wantVariable == "" {
				if len(problems) != 0 {
					t.Fatalf("problems %v, want none", problems)
				}
				if cfg.TLSCertFile != tc.vars["QUORUM_PLATFORM_TLS_CERT_FILE"] || cfg.TLSKeyFile != tc.vars["QUORUM_PLATFORM_TLS_KEY_FILE"] {
					t.Errorf("TLS pair %q and %q, want what was set", cfg.TLSCertFile, cfg.TLSKeyFile)
				}
				return
			}
			if len(problems) != 1 || problems[0].Variable != tc.wantVariable {
				t.Fatalf("problems %v, want exactly one, for %s", problems, tc.wantVariable)
			}
			if !strings.Contains(problems[0].String(), "both or neither") {
				t.Errorf("refusal %q does not say the pair is both or neither", problems[0])
			}
		})
	}

	t.Run("a certificate file that holds no certificate", func(t *testing.T) {
		_, problems := Load(env(map[string]string{
			"QUORUM_PLATFORM_TLS_CERT_FILE": "/run/tls/tls.crt",
			"QUORUM_PLATFORM_TLS_KEY_FILE":  "/run/tls/tls.key",
		}), anyFile, func(string) ([]byte, error) { return []byte("not a certificate"), nil })

		if len(problems) != 1 || problems[0].Variable != "QUORUM_PLATFORM_TLS_CERT_FILE" {
			t.Fatalf("problems %v, want exactly one, for the certificate file", problems)
		}
	})
}

func TestLoadRefusesALocalSignInOffLoopback(t *testing.T) {
	cases := []struct {
		name   string
		vars   map[string]string
		wantOK bool
	}{
		{name: "loopback", vars: map[string]string{"QUORUM_PLATFORM_LISTEN": "127.0.0.1:8080"}, wantOK: true},
		{name: "localhost", vars: map[string]string{"QUORUM_PLATFORM_LISTEN": "localhost:8080"}, wantOK: true},
		{name: "::1", vars: map[string]string{"QUORUM_PLATFORM_LISTEN": "[::1]:8080"}, wantOK: true},
		{name: "every interface", vars: map[string]string{
			"QUORUM_PLATFORM_LISTEN":     "0.0.0.0:8080",
			"QUORUM_PLATFORM_PUBLIC_URL": "http://localhost:8080",
		}},
		{name: "every interface in a published container", vars: map[string]string{
			"QUORUM_PLATFORM_LISTEN":                      "0.0.0.0:8080",
			"QUORUM_PLATFORM_PUBLIC_URL":                  "http://localhost:8080",
			"QUORUM_PLATFORM_LOCAL_PUBLISHED_ON_LOOPBACK": "true",
		}, wantOK: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, problems := Load(env(tc.vars), anyFile, noRead)

			if tc.wantOK {
				if len(problems) != 0 {
					t.Fatalf("problems %v, want none", problems)
				}
				return
			}
			const want = "QUORUM_PLATFORM_OIDC_ISSUER: is unset, and the platform listens on 0.0.0.0:8080, which is no loopback address: " +
				"set an OIDC issuer, or listen on 127.0.0.1 (in a container whose port is published on the host's 127.0.0.1 alone, " +
				"set QUORUM_PLATFORM_LOCAL_PUBLISHED_ON_LOOPBACK=true)"
			if len(problems) != 1 || problems[0].String() != want {
				t.Fatalf("problems %v, want exactly %q", problems, want)
			}
		})
	}
}

// The value goes to the provider in an address and is compared with what it answers, so it is one word of visible characters;
// and in the local mode, which no provider signs anyone in to, it would promise a check nothing makes.
func TestLoadRefusesAStepUpStrengthThatNamesNone(t *testing.T) {
	const variable = "QUORUM_PLATFORM_OIDC_STEP_UP_ACR"
	const noWord = variable + ": is no acr: it holds a space, a character that is not visible ASCII, or more than 200 characters: " +
		"set it to one value of your provider's acr_values_supported, such as gold"

	for name, tc := range map[string]struct {
		vars map[string]string
		want string
	}{
		"a word":                     {oidcEnv(map[string]string{variable: "gold"}), ""},
		"200 characters":             {oidcEnv(map[string]string{variable: strings.Repeat("a", 200)}), ""},
		"201 characters":             {oidcEnv(map[string]string{variable: strings.Repeat("a", 201)}), noWord},
		"two words":                  {oidcEnv(map[string]string{variable: "silver gold"}), noWord},
		"a tab":                      {oidcEnv(map[string]string{variable: "silver\tgold"}), noWord},
		"a letter that is not ASCII": {oidcEnv(map[string]string{variable: "doré"}), noWord},
		"no provider to ask it of": {map[string]string{variable: "gold"}, variable + ": names a strength to ask an identity provider for, and none is set: " +
			"set an OIDC issuer, or remove it"},
	} {
		t.Run(name, func(t *testing.T) {
			cfg, problems := Load(env(tc.vars), anyFile, noRead)

			if tc.want == "" {
				if len(problems) != 0 || cfg.OIDC == nil || cfg.OIDC.StepUpACR != tc.vars[variable] {
					t.Fatalf("problems %v and OIDC %+v, want the value taken", problems, cfg.OIDC)
				}
				return
			}
			if len(problems) != 1 || problems[0].String() != tc.want {
				t.Fatalf("problems %v, want exactly %q", problems, tc.want)
			}
		})
	}
}

func TestLoadNamesTheRolesOfLaterVersions(t *testing.T) {
	for _, role := range []string{"gateway", "guard", "scheduler"} {
		t.Run(role, func(t *testing.T) {
			_, problems := Load(env(map[string]string{"QUORUM_PLATFORM_ROLE": role}), anyFile, noRead)

			want := "QUORUM_PLATFORM_ROLE: is " + role + ", which is not in this version: " +
				"this release serves the role api alone: unset it or set api"
			if len(problems) != 1 || problems[0].String() != want {
				t.Fatalf("problems %v, want exactly %q", problems, want)
			}
		})
	}

	_, problems := Load(env(map[string]string{"QUORUM_PLATFORM_ROLE": "frobnicate"}), anyFile, noRead)
	if len(problems) != 1 || !strings.Contains(problems[0].String(), "api") {
		t.Errorf("problems %v, want one that names the role api", problems)
	}
}

func TestLaterRoleGivesTheWordsTheCommandLineAndTheVariableShare(t *testing.T) {
	const want = "is not in this version; this release serves the role api alone"
	for _, role := range []string{"gateway", "guard", "scheduler"} {
		if got, ok := LaterRole(role); !ok || got != want {
			t.Errorf("LaterRole(%q) = %q, %v, want %q", role, got, ok, want)
		}
	}
	if got, ok := LaterRole("api"); ok {
		t.Errorf("LaterRole(api) = %q, true, want false: api is served", got)
	}
}

func TestLoadRefusesAFileThatIsNotReadable(t *testing.T) {
	checkFile := func(path string) error {
		if path == "/run/secrets/client-secret" {
			return errors.New("open " + path + ": no such file or directory")
		}
		return nil
	}

	_, problems := Load(env(oidcEnv(nil)), checkFile, noRead)

	found := problemsOf("QUORUM_PLATFORM_OIDC_CLIENT_SECRET_FILE", problems)
	if len(problems) != 1 || len(found) != 1 {
		t.Fatalf("problems %v, want exactly one, for the client secret's file", problems)
	}
	if !strings.Contains(found[0].String(), "/run/secrets/client-secret") {
		t.Errorf("refusal %q does not name the file", found[0])
	}
}

func TestLoadRequiresWhatAnIssuerNeeds(t *testing.T) {
	_, problems := Load(env(map[string]string{
		"QUORUM_PLATFORM_LISTEN":      "0.0.0.0:8080",
		"QUORUM_PLATFORM_PUBLIC_URL":  "https://platform.example.com",
		"QUORUM_PLATFORM_OIDC_ISSUER": "https://keycloak.example.com/realms/example",
	}), anyFile, noRead)

	want := []string{"QUORUM_PLATFORM_OIDC_CLIENT_SECRET_FILE", "QUORUM_PLATFORM_SESSION_KEY_FILE"}
	if len(problems) != len(want) {
		t.Fatalf("problems %v, want one for each of %v", problems, want)
	}
	for i, p := range problems {
		if p.Variable != want[i] {
			t.Errorf("problem %d is for %s, want %s", i, p.Variable, want[i])
		}
	}
}

func TestLoadRefusesAnIssuerThatIsNotHTTPSOffLoopback(t *testing.T) {
	_, problems := Load(env(oidcEnv(map[string]string{
		"QUORUM_PLATFORM_OIDC_ISSUER": "http://keycloak.example.com/realms/example",
	})), anyFile, noRead)

	if len(problems) != 1 || problems[0].Variable != "QUORUM_PLATFORM_OIDC_ISSUER" {
		t.Fatalf("problems %v, want exactly one, for the issuer", problems)
	}

	cfg, problems := Load(env(oidcEnv(map[string]string{
		"QUORUM_PLATFORM_OIDC_ISSUER": "http://127.0.0.1:5556/dex",
	})), anyFile, noRead)
	if len(problems) != 0 || cfg.OIDC == nil || cfg.OIDC.Issuer != "http://127.0.0.1:5556/dex" {
		t.Errorf("problems %v and OIDC %+v, want the loopback issuer kept exactly", problems, cfg.OIDC)
	}
}

func TestCIIssuersDefaultToGitHubs(t *testing.T) {
	cfg, problems := Load(env(nil), anyFile, noRead)

	if len(problems) != 0 {
		t.Fatalf("problems %v, want none", problems)
	}
	if want := []string{"https://token.actions.githubusercontent.com"}; !slices.Equal(cfg.CI.Issuers, want) {
		t.Errorf("CI issuers %v, want %v", cfg.CI.Issuers, want)
	}
}

func TestCIIssuersNoneTurnsTheExchangeOff(t *testing.T) {
	cfg, problems := Load(env(map[string]string{"QUORUM_PLATFORM_CI_ISSUERS": "none"}), anyFile, noRead)

	if len(problems) != 0 {
		t.Fatalf("problems %v, want none", problems)
	}
	if len(cfg.CI.Issuers) != 0 {
		t.Errorf("CI issuers %v, want none: the exchange is off", cfg.CI.Issuers)
	}
}

func TestCIIssuersAreReadInTheLocalModeToo(t *testing.T) {
	cfg, problems := Load(env(map[string]string{"QUORUM_PLATFORM_CI_ISSUERS": "https://ci.example.com"}), anyFile, noRead)

	if len(problems) != 0 || cfg.OIDC != nil {
		t.Fatalf("problems %v and OIDC %+v, want the local mode with no problem", problems, cfg.OIDC)
	}
	if want := []string{"https://ci.example.com"}; !slices.Equal(cfg.CI.Issuers, want) {
		t.Errorf("CI issuers %v, want %v", cfg.CI.Issuers, want)
	}
}

// longIssuer is an https issuer of exactly size bytes.
func longIssuer(size int) string {
	const prefix = "https://ci.example.com/"
	return prefix + strings.Repeat("p", size-len(prefix))
}

func TestCIIssuersRefuseWhatIsNotHTTPSOffTheLoopback(t *testing.T) {
	const (
		fix  = "name each issuer's https address, or none"
		name = "QUORUM_PLATFORM_CI_ISSUERS"
	)
	cases := []struct {
		name  string
		value string
		want  []string
	}{
		{"http off the loopback", "http://ci.example.com",
			[]string{name + ": is http://ci.example.com, which is not https and not on a loopback address: " + fix}},
		{"credentials", "https://user:pw-123@ci.example.com",
			[]string{name + ": holds an entry that carries credentials: " + fix}},
		{"a user alone", "https://user@ci.example.com",
			[]string{name + ": holds an entry that carries credentials: " + fix}},
		{"credentials on http", "http://user@ci.example.com",
			[]string{name + ": holds an entry that carries credentials: " + fix}},
		{"a query", "https://ci.example.com?audience=x",
			[]string{name + ": holds an entry with a query or a fragment: " + fix}},
		{"a fragment", "https://ci.example.com#x",
			[]string{name + ": holds an entry with a query or a fragment: " + fix}},
		{"an entry of 513 bytes", longIssuer(513),
			[]string{name + ": holds an entry of more than 512 bytes: " + fix}},
		{"no host", "https:///oidc", []string{name + ": holds an entry that is no URL: " + fix}},
		// A port is no host name: the URL's Host is :443, and the issuer would fail every exchange as unavailable.
		{"a port and no host name", "https://:443", []string{name + ": holds an entry that is no URL: " + fix}},
		{"a loopback scheme with a port and no host name", "http://:5556/oidc", []string{name + ": holds an entry that is no URL: " + fix}},
		{"a word that is no URL", "github", []string{name + ": holds an entry that is no URL: " + fix}},
		{"none beside an issuer", "none,https://ci.example.com", []string{name + ": holds an entry that is no URL: " + fix}},
		{"an empty entry", "https://ci.example.com,,https://ci2.example.com", []string{name + ": holds an entry that is no URL: " + fix}},
		{"five issuers", "https://a.example.com,https://b.example.com,https://c.example.com,https://d.example.com,https://e.example.com",
			[]string{name + ": names 5 issuers, more than the 4 this release trusts: name 4 at most"}},
		{"a duplicate", "https://ci.example.com,https://other.example.com,https://ci.example.com",
			[]string{name + ": names https://ci.example.com twice: name each issuer once"}},
		{"every entry is judged", "http://a.example.com,https://b.example.com?x=1",
			[]string{
				name + ": is http://a.example.com, which is not https and not on a loopback address: " + fix,
				name + ": holds an entry with a query or a fragment: " + fix,
			}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg, problems := Load(env(map[string]string{name: tc.value}), anyFile, noRead)

			var got []string
			for _, p := range problems {
				got = append(got, p.String())
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("problems\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(tc.want, "\n"))
			}
			if len(cfg.CI.Issuers) != 0 {
				t.Errorf("CI issuers %v kept beside a problem: a setting that is wrong trusts nothing", cfg.CI.Issuers)
			}
			if strings.Contains(strings.Join(got, "\n"), "pw-123") || strings.Contains(strings.Join(got, "\n"), "ppppp") {
				t.Errorf("a refusal repeats what the entry holds: %v", got)
			}
		})
	}

	for _, accepted := range []string{
		"http://127.0.0.1:5556", "http://localhost:5556", "http://[::1]:5556", "https://ci.example.com/oidc", longIssuer(512),
		"https://a.example.com,https://b.example.com,https://c.example.com,https://d.example.com",
	} {
		cfg, problems := Load(env(map[string]string{name: accepted}), anyFile, noRead)
		if len(problems) != 0 || strings.Join(cfg.CI.Issuers, ",") != accepted {
			t.Errorf("%s: problems %v and issuers %v, want none and the list kept exactly", accepted, problems, cfg.CI.Issuers)
		}
	}
}

func TestLoadTreatsAnEmptyVariableAsUnset(t *testing.T) {
	cfg, problems := Load(env(map[string]string{
		"QUORUM_PLATFORM_LISTEN":       "",
		"QUORUM_PLATFORM_OIDC_ISSUER":  "",
		"QUORUM_PLATFORM_SESSION_IDLE": "  ",
		"QUORUM_PLATFORM_OIDC_CA_FILE": "",
		"QUORUM_PLATFORM_CI_ISSUERS":   "",
		"PGPASSWORD":                   "",
	}), anyFile, noRead)

	if len(problems) != 0 {
		t.Fatalf("problems %v, want none: a rendered but empty value is unset", problems)
	}
	if cfg.Listen != "127.0.0.1:8080" || cfg.OIDC != nil || cfg.SessionIdle != time.Hour || len(cfg.CI.Issuers) != 1 {
		t.Errorf("config %+v, want the defaults", cfg)
	}
}

func TestProblemIsAnError(t *testing.T) {
	var err error = Problem{Variable: "QUORUM_PLATFORM_LISTEN", What: "w", Fix: "f"}
	var problem Problem
	if !errors.As(err, &problem) || err.Error() != "QUORUM_PLATFORM_LISTEN: w: f" {
		t.Errorf("error %q, want the problem's line", err)
	}
}

func TestLoadMigratorReadsTheDatabaseAndTheOrganizationAlone(t *testing.T) {
	// The environment of a pod's init container next to the app's: the pod's address
	// and settings the migration never reads, each of which Load would refuse.
	vars := map[string]string{
		"QUORUM_PLATFORM_DATABASE_URL":           "postgres://quorum_platform@db.example.com:5432/quorum_platform",
		"QUORUM_PLATFORM_DATABASE_PASSWORD_FILE": "/run/secrets/database/password",
		"QUORUM_PLATFORM_ORGANIZATION":           "Example Inc",
		"QUORUM_PLATFORM_LISTEN":                 "0.0.0.0:8080",
		"QUORUM_PLATFORM_TLS_CERT_FILE":          "/run/secrets/tls/tls.crt",
		"QUORUM_PLATFORM_LOG_LEVEL":              "loud",
		"QUORUM_PLATFORM_SESSION_IDLE":           "forever",
	}

	got, problems := LoadMigrator(env(vars), anyFile)

	if len(problems) != 0 {
		t.Fatalf("LoadMigrator refused %v, want it to read the database and the organization alone", problems)
	}
	want := Migrator{
		Database:     Database{URL: vars["QUORUM_PLATFORM_DATABASE_URL"], PasswordFile: vars["QUORUM_PLATFORM_DATABASE_PASSWORD_FILE"]},
		Organization: "Example Inc",
	}
	if got != want {
		t.Errorf("LoadMigrator read %+v, want %+v", got, want)
	}

	if _, problems := Load(env(vars), anyFile, noRead); len(problems) == 0 {
		t.Error("Load accepts this environment, so the test shows nothing of what LoadMigrator leaves unread")
	}
}

func TestLoadMigratorRefusesTheSecretsAndTheSettingsLoadRefuses(t *testing.T) {
	for _, tc := range []struct {
		name     string
		vars     map[string]string
		variable string
	}{
		{"a password in the URL", map[string]string{"QUORUM_PLATFORM_DATABASE_URL": "postgres://owner:hunter2@db.example.com/quorum_platform"}, "QUORUM_PLATFORM_DATABASE_URL"},
		{"a password in the environment", map[string]string{"PGPASSWORD": "hunter2"}, "PGPASSWORD"},
		{"a password file that is not there", map[string]string{"QUORUM_PLATFORM_DATABASE_PASSWORD_FILE": "/missing"}, "QUORUM_PLATFORM_DATABASE_PASSWORD_FILE"},
		{"an organization with a control character", map[string]string{"QUORUM_PLATFORM_ORGANIZATION": "Example\x07Inc"}, "QUORUM_PLATFORM_ORGANIZATION"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkFile := func(path string) error {
				if path == "/missing" {
					return errors.New("no such file")
				}
				return nil
			}
			_, migrateProblems := LoadMigrator(env(tc.vars), checkFile)
			_, loadProblems := Load(env(tc.vars), checkFile, noRead)

			got, want := problemsOf(tc.variable, migrateProblems), problemsOf(tc.variable, loadProblems)
			if len(want) == 0 {
				t.Fatalf("Load does not refuse %s here, so the test shows nothing", tc.variable)
			}
			if !slices.Equal(got, want) {
				t.Errorf("LoadMigrator refuses %v, want what Load refuses, %v", got, want)
			}
			for _, p := range migrateProblems {
				if strings.Contains(p.String(), "hunter2") {
					t.Errorf("a refusal repeats the secret: %s", p)
				}
			}
		})
	}
}
