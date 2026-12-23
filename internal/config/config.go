// Package config reads the platform's settings from the environment and checks
// every one of them before anything binds a port. A setting that is wrong is
// listed with its fix, together with every other that is, so an operator
// corrects them in one pass rather than one restart each.
package config

import (
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Problem is one setting the platform refuses: the variable, what is wrong with
// it and what to change. It prints as a single line an operator can act on.
type Problem struct {
	Variable, What, Fix string
}

func (p Problem) String() string { return p.Variable + ": " + p.What + ": " + p.Fix }

// Error lets a problem travel as an error out of the code that finds it late,
// such as loading the TLS pair, and still be printed as the setting's line.
func (p Problem) Error() string { return p.String() }

// Database is how the platform reaches PostgreSQL: a connection that holds no
// password, and the file the password is read from.
type Database struct {
	URL          string
	PasswordFile string
}

// OIDC is the identity provider the platform signs people in through. A nil
// *OIDC in the Config is the local mode, where a one-time code stands in.
type OIDC struct {
	Issuer           string
	CAFile           string
	ClientID         string
	ClientSecretFile string
	SessionKeyFile   string
	// StepUpACR is the acr a person's sign-in must be of before they change who can do what, empty when any is taken.
	StepUpACR string
}

// IssuerHost is the issuer's host: the name people know the provider by, which
// the platform shows in place of the provider's product, since it cannot tell it.
func (o OIDC) IssuerHost() string {
	issuer, err := url.Parse(o.Issuer)
	if err != nil {
		return ""
	}
	return issuer.Host
}

// CI is what the platform trusts of continuous integration: the issuers whose tokens a CI job may
// exchange for a submit token. An empty list is the exchange off.
type CI struct {
	Issuers []string
}

// Config is every setting, validated. Secrets are never in it, only the files
// that hold them.
type Config struct {
	Listen                   string
	InternalListen           string
	PublicURL                *url.URL
	TLSCertFile, TLSKeyFile  string
	Role                     string
	Database                 Database
	DatabaseWait             time.Duration
	Organization             string
	OIDC                     *OIDC
	SessionIdle, SessionMax  time.Duration
	BootstrapAdmin           string
	LocalPublishedOnLoopback bool
	MaxResultBytes           int64
	CI                       CI
	CSPReportOnly            bool
	StorageEncrypted         *bool
	LogFormat, LogLevel      string
}

const (
	prefix = "QUORUM_PLATFORM_"

	minSessionIdle = 5 * time.Minute
	maxSessionIdle = 24 * time.Hour
	maxSessionMax  = 7 * 24 * time.Hour

	// defaultDatabaseWait is how long serve waits for a database that does not answer: a failover, or a database that
	// restarts with the platform, is over by then.
	defaultDatabaseWait = time.Minute
	maxDatabaseWait     = 10 * time.Minute

	// DefaultMaxResultBytes is the most a result may hold when QUORUM_PLATFORM_MAX_RESULT_BYTES says
	// nothing: the cap an upload is read through.
	DefaultMaxResultBytes = 16 << 20
	minResultBytes        = 1 << 20
	maxResultBytes        = 256 << 20

	// GitHubIssuer is GitHub Actions' issuer, which the platform trusts when QUORUM_PLATFORM_CI_ISSUERS says
	// nothing, so that CI on GitHub works with no setting.
	GitHubIssuer = "https://token.actions.githubusercontent.com"
	maxCIIssuers = 4
	// maxCIIssuerBytes is the longest issuer the platform trusts: the bound the database holds the issuer of a
	// trust binding and of a submit token to, so that a configured issuer can never fail it.
	maxCIIssuerBytes = 512
)

// laterRoles are the roles of the binary that this version does not serve. The
// three are the runners' execution plane, so one phrase says it for all of them.
// They are known, so that a person who asks for one is told it is not in this
// version, and refused, so that nothing starts as a role that is not there.
var laterRoles = map[string]bool{"gateway": true, "guard": true, "scheduler": true}

const laterRoleWhen = "is not in this version"

// LaterRole says why a role cannot be served, in the words the command line and
// the environment variable share, when it is one this version does not serve.
func LaterRole(role string) (string, bool) {
	if !laterRoles[role] {
		return "", false
	}
	return laterRoleWhen + "; this release serves the role api alone", true
}

// CheckFile is the real checkFile: the path names a regular file this process
// can open. A secret mounted from Kubernetes is a symlink to one, which Stat follows.
func CheckFile(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("not a regular file")
	}
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	return file.Close()
}

// ReadFile is the real readFile, for the files that hold no secret. It reads at
// most a megabyte: a certificate or a bundle of them is far smaller, and a path
// that names something endless should not be read to its end.
func ReadFile(path string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	content, err := io.ReadAll(io.LimitReader(file, 1<<20+1))
	if err != nil {
		return nil, err
	}
	if len(content) > 1<<20 {
		return nil, errors.New("larger than 1 MiB")
	}
	return content, nil
}

// Load reads the platform's settings, in the order the configuration page lists
// them, and returns every problem with them at once.
//
// checkFile says whether a path names a readable regular file, which is asked
// of every _FILE setting. readFile reads the files that hold no secret, the CA
// bundle and the TLS certificate: a secret is read by the code that uses it,
// never here.
func Load(env func(string) (string, bool), checkFile func(string) error, readFile func(string) ([]byte, error)) (Config, []Problem) {
	l := &loader{env: env, checkFile: checkFile, readFile: readFile}
	var cfg Config

	cfg.Listen = l.address("LISTEN", "127.0.0.1:8080")
	cfg.InternalListen = l.address("INTERNAL_LISTEN", "127.0.0.1:9090")
	if cfg.InternalListen == cfg.Listen {
		l.fail("INTERNAL_LISTEN", "is the same address as "+prefix+"LISTEN",
			"give the probes and the metrics a port of their own")
	}
	cfg.PublicURL = l.publicURL(cfg.Listen)
	cfg.TLSCertFile, cfg.TLSKeyFile = l.tlsPair()
	cfg.Role = l.role()
	cfg.Database = l.database()
	cfg.DatabaseWait = l.databaseWait()
	cfg.Organization = l.organization()
	cfg.OIDC = l.oidc(cfg.Listen)
	cfg.SessionIdle, cfg.SessionMax = l.sessions()
	cfg.BootstrapAdmin = l.get("BOOTSTRAP_ADMIN")
	cfg.LocalPublishedOnLoopback = l.boolean("LOCAL_PUBLISHED_ON_LOOPBACK", false)
	cfg.MaxResultBytes = l.resultBytes()
	cfg.CI = l.ci()
	cfg.CSPReportOnly = l.boolean("CSP_REPORT_ONLY", false)
	cfg.StorageEncrypted = l.optionalBoolean("STORAGE_ENCRYPTED")
	cfg.LogFormat = l.oneOf("LOG_FORMAT", "json", "json", "text")
	cfg.LogLevel = l.oneOf("LOG_LEVEL", "info", "debug", "info", "warn", "error")

	return cfg, l.problems
}

// Variables is every variable Load reads as a setting, in the order the configuration page lists
// them. A test holds it to what Load asks its environment for, so that the list the docs are read
// against is never a second one kept by hand.
func Variables() []string {
	names := []string{
		"LISTEN", "INTERNAL_LISTEN", "PUBLIC_URL", "TLS_CERT_FILE", "TLS_KEY_FILE", "ROLE",
		"DATABASE_URL", "DATABASE_PASSWORD_FILE", "DATABASE_WAIT", "ORGANIZATION",
		"OIDC_ISSUER", "OIDC_CA_FILE", "OIDC_CLIENT_ID", "OIDC_CLIENT_SECRET_FILE", "SESSION_KEY_FILE",
		"OIDC_STEP_UP_ACR", "SESSION_IDLE", "SESSION_MAX", "BOOTSTRAP_ADMIN", "LOCAL_PUBLISHED_ON_LOOPBACK",
		"MAX_RESULT_BYTES", "CI_ISSUERS", "CSP_REPORT_ONLY", "STORAGE_ENCRYPTED", "LOG_FORMAT", "LOG_LEVEL",
	}
	for i, name := range names {
		names[i] = prefix + name
	}
	return names
}

// Refused is every variable Load asks for only to say no: a secret as the variable itself, where
// the setting wants a file that holds it. Setting one is a problem, never a setting.
func Refused() []string {
	return []string{
		prefix + "TLS_KEY", prefix + "DATABASE_PASSWORD", prefix + "OIDC_CLIENT_SECRET", prefix + "SESSION_KEY",
		"PGPASSWORD", "PGSSLPASSWORD",
	}
}

// Migrator is the settings migrate reads: the database it connects to as the owner, and
// the organization it writes. Nothing else the platform serves with is its business.
type Migrator struct {
	Database     Database
	Organization string
}

// LoadMigrator reads the settings migrate uses and returns every problem with them at once.
// It reads them as Load does, through the same code, so that the two cannot drift: a secret
// in the environment is refused exactly as there. The public URL, the issuer, the TLS pair and
// the rest are the app's, and an init container holds none of them.
func LoadMigrator(env func(string) (string, bool), checkFile func(string) error) (Migrator, []Problem) {
	l := &loader{env: env, checkFile: checkFile}
	var m Migrator

	m.Database = l.database()
	m.Organization = l.organization()

	return m, l.problems
}

type loader struct {
	env       func(string) (string, bool)
	checkFile func(string) error
	readFile  func(string) ([]byte, error)
	problems  []Problem
}

// get is a setting's value with its white space trimmed, and "" when it is
// unset or empty: a chart renders an unset value as an empty one.
func (l *loader) get(name string) string {
	value, _ := l.env(prefix + name)
	return strings.TrimSpace(value)
}

func (l *loader) fail(name, what, fix string) {
	l.problems = append(l.problems, Problem{Variable: prefix + name, What: what, Fix: fix})
}

func (l *loader) failVariable(variable, what, fix string) {
	l.problems = append(l.problems, Problem{Variable: variable, What: what, Fix: fix})
}

// refuseSecretInEnvironment refuses a secret given as the variable itself, which
// every child process inherits and /proc shows, and names the file variable that
// holds it instead. The value is never repeated.
func (l *loader) refuseSecretInEnvironment(variable, fileName string) {
	if value, _ := l.env(variable); strings.TrimSpace(value) != "" {
		l.failVariable(variable, "a secret in the environment reaches every child process and /proc",
			"set "+prefix+fileName+" to a file that holds it")
	}
}

// file checks a _FILE setting and returns its path, "" when unset.
func (l *loader) file(name string, required bool, requiredBecause string) string {
	path := l.get(name)
	if path == "" {
		if required {
			l.fail(name, "is unset, and "+requiredBecause, "set it to the file that holds it")
		}
		return ""
	}
	if err := l.checkFile(path); err != nil {
		l.fail(name, fmt.Sprintf("names %s, which is not a readable file (%v)", path, err),
			"mount the file there, or correct the path")
		return ""
	}
	return path
}

func (l *loader) address(name, fallback string) string {
	value := l.get(name)
	if value == "" {
		return fallback
	}
	_, port, err := net.SplitHostPort(value)
	if err != nil {
		l.fail(name, fmt.Sprintf("%q is no host:port address", value), "write it as host:port, like 127.0.0.1:8080 or :8080")
		return fallback
	}
	if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
		l.fail(name, fmt.Sprintf("the port in %q is not a number from 1 to 65535", value), "write it as host:port, like 127.0.0.1:8080 or :8080")
		return fallback
	}
	return value
}

func loopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// LoopbackHost says whether a URL's host, as url.Hostname gives it, names this machine:
// each of LocalNames, and every other address the configuration reads as the loopback.
func LoopbackHost(host string) bool { return loopbackHost(host) }

// LocalNames are the three hosts the local sign-in answers on, localhost,
// 127.0.0.1 and [::1], written as a Host header carries them. They are the one
// list: the server's Host check admits these and no other loopback address, and
// the public URL of the local mode must be one of them.
func LocalNames() []string { return []string{"localhost", "127.0.0.1", "[::1]"} }

// IsLocalName says whether a URL's host, as url.Hostname gives it, is one of them. The
// local sign-in's cookie, which has no __Host- prefix and no Secure, is set on such an
// origin alone.
func IsLocalName(host string) bool {
	for _, name := range LocalNames() {
		if strings.EqualFold(host, strings.Trim(name, "[]")) {
			return true
		}
	}
	return false
}

// LoopbackAddress says whether a host:port address listens on the loopback alone.
// An empty host listens on every interface, and is not.
func LoopbackAddress(address string) bool {
	host, _, err := net.SplitHostPort(address)
	return err == nil && loopbackHost(host)
}

func (l *loader) publicURL(listen string) *url.URL {
	raw := l.get("PUBLIC_URL")
	if raw == "" {
		if !LoopbackAddress(listen) {
			l.fail("PUBLIC_URL", fmt.Sprintf("is unset, and the platform listens on %s, which is no loopback address", listen),
				"set it to the origin people open, like https://platform.example.com")
			return nil
		}
		_, port, _ := net.SplitHostPort(listen)
		fallback := &url.URL{Scheme: "http", Host: net.JoinHostPort("localhost", port)}
		if !l.localMode() {
			l.fail("PUBLIC_URL", fmt.Sprintf("is unset, and its default, %s, is http, where a browser may drop the OIDC sign-in's Secure cookies, "+
				"on the loopback too", fallback), httpsFix(fallback.Host))
			return nil
		}
		return fallback
	}
	parsed, err := url.Parse(raw)
	switch {
	case err != nil || parsed.Host == "":
		l.fail("PUBLIC_URL", "is no URL", "set it to the origin people open, like https://platform.example.com")
	case parsed.User != nil:
		l.fail("PUBLIC_URL", "carries credentials", "set it to the origin people open, with no user or password in it")
	case parsed.Scheme != "http" && parsed.Scheme != "https":
		l.fail("PUBLIC_URL", fmt.Sprintf("is %s, which is neither https nor http", raw), "set it to the https:// origin people open")
	case (parsed.Path != "" && parsed.Path != "/") || parsed.RawQuery != "" || parsed.Fragment != "" || parsed.ForceQuery:
		l.fail("PUBLIC_URL", fmt.Sprintf("is %s, which is more than an origin", raw),
			"set it to the origin alone: a scheme and a host, such as https://platform.example.com, with no path, query or fragment")
	case l.localMode() && !IsLocalName(parsed.Hostname()):
		// The Host check of the local mode admits these three names and no other host, so
		// this public URL would load and then see every request answered 421.
		_, port, _ := net.SplitHostPort(listen)
		l.fail("PUBLIC_URL", fmt.Sprintf("is %s, which is no loopback name, and the local sign-in answers on localhost, 127.0.0.1 and [::1] alone", raw),
			"set an OIDC issuer, or set it to http://"+net.JoinHostPort("localhost", port))
	case parsed.Scheme == "http" && !loopbackHost(parsed.Hostname()):
		l.fail("PUBLIC_URL", fmt.Sprintf("is %s, which is not https and not on a loopback address", raw),
			"set the https:// origin people open: TLS may end at a gateway in front of the platform, but the address people open is https")
	case parsed.Scheme == "http" && !l.localMode():
		// The OIDC mode's cookies are __Host- and Secure, which WebKit drops on http
		// loopback: the sign-in would then fail as if it had expired.
		l.fail("PUBLIC_URL", fmt.Sprintf("is %s, and the OIDC sign-in's cookies are Secure, which a browser may drop on http, on the loopback too", raw),
			httpsFix(parsed.Host))
	default:
		return &url.URL{Scheme: parsed.Scheme, Host: parsed.Host}
	}
	return nil
}

// httpsFix is the fix of an http public URL with an issuer: the same host, in https.
func httpsFix(host string) string {
	return "set " + prefix + "PUBLIC_URL to https://" + host + ", since the sign-in's cookies need https"
}

// holdsCertificate says whether a file's bytes hold at least one PEM
// certificate, and every certificate in it parses.
func holdsCertificate(content []byte) bool {
	found := false
	for {
		block, rest := pem.Decode(content)
		if block == nil {
			return found
		}
		content = rest
		if block.Type != "CERTIFICATE" {
			continue
		}
		if _, err := x509.ParseCertificate(block.Bytes); err != nil {
			return false
		}
		found = true
	}
}

func (l *loader) tlsPair() (certFile, keyFile string) {
	l.refuseSecretInEnvironment(prefix+"TLS_KEY", "TLS_KEY_FILE")
	cert, key := l.get("TLS_CERT_FILE"), l.get("TLS_KEY_FILE")
	switch {
	case cert != "" && key == "":
		l.fail("TLS_KEY_FILE", "is unset, and "+prefix+"TLS_CERT_FILE is set",
			"set both or neither: the app's port serves TLS only with a certificate and its key")
		return "", ""
	case cert == "" && key != "":
		l.fail("TLS_CERT_FILE", "is unset, and "+prefix+"TLS_KEY_FILE is set",
			"set both or neither: the app's port serves TLS only with a certificate and its key")
		return "", ""
	case cert == "":
		return "", ""
	}
	certFile = l.file("TLS_CERT_FILE", false, "")
	keyFile = l.file("TLS_KEY_FILE", false, "")
	if certFile != "" {
		content, err := l.readFile(certFile)
		if err != nil || !holdsCertificate(content) {
			l.fail("TLS_CERT_FILE", fmt.Sprintf("names %s, which holds no PEM certificate", certFile),
				"point it at the certificate the app's port serves, in PEM")
			certFile = ""
		}
	}
	if certFile == "" || keyFile == "" {
		return "", ""
	}
	return certFile, keyFile
}

func (l *loader) role() string {
	role := l.get("ROLE")
	if role == "" || role == "api" {
		return "api"
	}
	const fix = "this release serves the role api alone: unset it or set api"
	if _, later := LaterRole(role); later {
		l.fail("ROLE", "is "+role+", which "+laterRoleWhen, fix)
	} else {
		l.fail("ROLE", fmt.Sprintf("is %q, which is no role of the binary", role), fix)
	}
	return "api"
}

// passwordPair finds the two secrets libpq reads in a key and value connection
// string: the connection's password and its client key's, sslpassword. The
// second group is "ssl" for the latter.
var passwordPair = regexp.MustCompile(`(?i)(^|\s)(ssl)?password\s*=`)

// keyPassphraseFix is the fix for every form of sslpassword: this release reads
// no passphrase for a client key, so there is no file to move it to.
const keyPassphraseFix = "remove it: this release reads no client key's passphrase"

// urlSecrets says which of the two secrets a connection string carries.
type urlSecrets struct{ password, keyPassphrase bool }

func (l *loader) database() Database {
	var db Database
	if raw := l.get("DATABASE_URL"); raw != "" {
		db.URL = raw
		secrets, problem := checkDatabaseURL(raw)
		if problem != "" {
			// Neither message repeats the URL: it may hold a password, and a parse
			// error quotes it.
			l.fail("DATABASE_URL", problem, "write it as postgres://user@host:5432/name, with the password in "+prefix+"DATABASE_PASSWORD_FILE")
			db.URL = ""
		}
		if secrets.password {
			l.fail("DATABASE_URL", "a password in the URL is a secret in the environment, which reaches every child process and /proc",
				"remove it and set "+prefix+"DATABASE_PASSWORD_FILE to a file that holds it")
			db.URL = ""
		}
		if secrets.keyPassphrase {
			l.fail("DATABASE_URL", "an sslpassword in the URL is a secret in the environment, which reaches every child process and /proc",
				keyPassphraseFix)
			db.URL = ""
		}
	}
	l.refuseSecretInEnvironment("PGPASSWORD", "DATABASE_PASSWORD_FILE")
	if value, _ := l.env("PGSSLPASSWORD"); strings.TrimSpace(value) != "" {
		l.failVariable("PGSSLPASSWORD", "a secret in the environment reaches every child process and /proc", keyPassphraseFix)
	}
	l.refuseSecretInEnvironment(prefix+"DATABASE_PASSWORD", "DATABASE_PASSWORD_FILE")
	db.PasswordFile = l.file("DATABASE_PASSWORD_FILE", false, "")
	return db
}

// checkDatabaseURL says which secrets a connection string carries, in any form
// pgx reads one (userinfo, a query parameter, a key and value pair), or what
// makes it unusable.
func checkDatabaseURL(raw string) (secrets urlSecrets, problem string) {
	if !strings.Contains(raw, "://") {
		for _, match := range passwordPair.FindAllStringSubmatch(raw, -1) {
			if match[2] == "" {
				secrets.password = true
			} else {
				secrets.keyPassphrase = true
			}
		}
		return secrets, ""
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return urlSecrets{}, "is no valid URL"
	}
	if parsed.Scheme != "postgres" && parsed.Scheme != "postgresql" {
		return urlSecrets{}, "is neither a postgres:// URL nor host=... key and value pairs"
	}
	if _, set := parsed.User.Password(); set {
		secrets.password = true
	}
	for key := range parsed.Query() {
		switch {
		case strings.EqualFold(key, "password"):
			secrets.password = true
		case strings.EqualFold(key, "sslpassword"):
			secrets.keyPassphrase = true
		}
	}
	return secrets, ""
}

func (l *loader) organization() string {
	name := l.get("ORGANIZATION")
	if name == "" {
		return "default"
	}
	if n := len([]rune(name)); n > 100 || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		l.fail("ORGANIZATION", "is longer than 100 characters or holds a control character", "use a name of 1 to 100 printable characters")
		return "default"
	}
	return name
}

// localMode says whether no issuer is set, which is the local sign-in.
func (l *loader) localMode() bool { return l.get("OIDC_ISSUER") == "" }

func (l *loader) oidc(listen string) *OIDC {
	// The local mode may not be reached from the network: its sign-in is a code
	// printed on a console, so whoever can reach the port is whoever holds the console.
	if l.localMode() {
		if !LoopbackAddress(listen) && l.get("LOCAL_PUBLISHED_ON_LOOPBACK") != "true" {
			l.fail("OIDC_ISSUER", fmt.Sprintf("is unset, and the platform listens on %s, which is no loopback address", listen),
				"set an OIDC issuer, or listen on 127.0.0.1 (in a container whose port is published on the host's 127.0.0.1 alone, "+
					"set "+prefix+"LOCAL_PUBLISHED_ON_LOOPBACK=true)")
		}
		l.refuseSecretInEnvironment(prefix+"OIDC_CLIENT_SECRET", "OIDC_CLIENT_SECRET_FILE")
		l.refuseSecretInEnvironment(prefix+"SESSION_KEY", "SESSION_KEY_FILE")
		if l.get("OIDC_STEP_UP_ACR") != "" {
			l.fail("OIDC_STEP_UP_ACR", "names a strength to ask an identity provider for, and none is set", "set an OIDC issuer, or remove it")
		}
		return nil
	}

	issuer := l.get("OIDC_ISSUER")
	o := &OIDC{Issuer: issuer, ClientID: "quorum-platform"}
	parsed, err := url.Parse(issuer)
	switch {
	case err != nil || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "":
		l.fail("OIDC_ISSUER", "is no issuer URL", "set it to the provider's issuer, such as https://keycloak.example.com/realms/example")
	case parsed.Scheme != "https" && (parsed.Scheme != "http" || !loopbackHost(parsed.Hostname())):
		l.fail("OIDC_ISSUER", "is not https and not on a loopback address",
			"set the provider's https:// issuer (http:// is for a provider on the loopback, in tests)")
	}
	o.CAFile = l.file("OIDC_CA_FILE", false, "")
	if o.CAFile != "" {
		if content, err := l.readFile(o.CAFile); err != nil || !holdsCertificate(content) {
			l.fail("OIDC_CA_FILE", fmt.Sprintf("names %s, which holds no PEM certificate", o.CAFile),
				"point it at a PEM bundle the issuer's certificate chains to")
			o.CAFile = ""
		}
	}
	if id := l.get("OIDC_CLIENT_ID"); id != "" {
		o.ClientID = id
	}
	l.refuseSecretInEnvironment(prefix+"OIDC_CLIENT_SECRET", "OIDC_CLIENT_SECRET_FILE")
	o.ClientSecretFile = l.file("OIDC_CLIENT_SECRET_FILE", true, "an issuer needs its client's secret")
	l.refuseSecretInEnvironment(prefix+"SESSION_KEY", "SESSION_KEY_FILE")
	o.SessionKeyFile = l.file("SESSION_KEY_FILE", true, "an issuer needs the key that seals what a session keeps")
	if o.StepUpACR = l.get("OIDC_STEP_UP_ACR"); !visible(o.StepUpACR, 200) {
		l.fail("OIDC_STEP_UP_ACR", "is no acr: it holds a space, a character that is not visible ASCII, or more than 200 characters",
			"set it to one value of your provider's acr_values_supported, such as gold")
	}
	return o
}

// visible says whether s is at most the characters given, each of them visible ASCII and none a space.
func visible(s string, most int) bool {
	return len(s) <= most && !strings.ContainsFunc(s, func(r rune) bool { return r <= ' ' || r > '~' })
}

// ShortDuration writes a duration as people do: 1h, not 1h0m0s, and 5m, not 5m0s.
func ShortDuration(d time.Duration) string {
	s := d.String()
	if strings.HasSuffix(s, "m0s") {
		s = s[:len(s)-2]
	}
	if strings.HasSuffix(s, "h0m") {
		s = s[:len(s)-2]
	}
	return s
}

// databaseWait is how long serve waits for a database that does not answer, none at 0.
func (l *loader) databaseWait() time.Duration {
	value := l.get("DATABASE_WAIT")
	if value == "" {
		return defaultDatabaseWait
	}
	wait, err := time.ParseDuration(value)
	if err != nil || wait < 0 || wait > maxDatabaseWait {
		l.fail("DATABASE_WAIT", fmt.Sprintf("is %s, which is no duration from 0 to 10m", value), "set a duration from 0, which does not wait, to 10m, such as 1m")
		return defaultDatabaseWait
	}
	return wait
}

func (l *loader) sessions() (idle, max time.Duration) {
	idle, max = time.Hour, 12*time.Hour
	idleOK := true
	if value := l.get("SESSION_IDLE"); value != "" {
		parsed, err := time.ParseDuration(value)
		if err != nil || parsed < minSessionIdle || parsed > maxSessionIdle {
			l.fail("SESSION_IDLE", fmt.Sprintf("is %s, outside 5m to 24h", value), "set a duration from 5m to 24h, such as 1h")
			idleOK = false
		} else {
			idle = parsed
		}
	}
	value := l.get("SESSION_MAX")
	if value == "" {
		// The default max holds only for an idle time within it: a session would end at
		// its max before it could ever be idle for longer.
		if idleOK && idle > max {
			l.fail("SESSION_IDLE", fmt.Sprintf("is %s, longer than the most a session lives, which is %s while %sSESSION_MAX is unset",
				ShortDuration(idle), ShortDuration(max), prefix),
				fmt.Sprintf("set %sSESSION_MAX to %s or more, up to 7 days (168h), or an idle time of %s at most", prefix, ShortDuration(idle), ShortDuration(max)))
		}
		return idle, max
	}
	parsed, err := time.ParseDuration(value)
	switch {
	case err != nil || parsed > maxSessionMax:
		l.fail("SESSION_MAX", fmt.Sprintf("is %s, which is no duration up to 7 days", value),
			fmt.Sprintf("set a duration from the idle time (%s) to 7 days (168h), such as 12h", ShortDuration(idle)))
	case idleOK && parsed < idle:
		l.fail("SESSION_MAX", fmt.Sprintf("is %s, under the idle time of %s", value, ShortDuration(idle)),
			fmt.Sprintf("set a duration from the idle time (%s) to 7 days (168h), such as 12h", ShortDuration(idle)))
	default:
		max = parsed
	}
	return idle, max
}

func (l *loader) boolean(name string, fallback bool) bool {
	switch value := l.get(name); value {
	case "":
		return fallback
	case "true":
		return true
	case "false":
		return false
	default:
		l.fail(name, fmt.Sprintf("is %q, which is neither true nor false", value), "set true or false")
		return fallback
	}
}

func (l *loader) optionalBoolean(name string) *bool {
	if l.get(name) == "" {
		return nil
	}
	value := l.boolean(name, false)
	return &value
}

func (l *loader) resultBytes() int64 {
	value := l.get("MAX_RESULT_BYTES")
	if value == "" {
		return DefaultMaxResultBytes
	}
	parsed, err := strconv.ParseInt(value, 10, 64)
	if err != nil || parsed < minResultBytes || parsed > maxResultBytes {
		l.fail("MAX_RESULT_BYTES", fmt.Sprintf("is %s, outside 1 MiB (%d) to 256 MiB (%d) bytes", value, minResultBytes, maxResultBytes),
			"set a whole number of bytes from 1048576 to 268435456, such as 16777216")
		return DefaultMaxResultBytes
	}
	return parsed
}

// ci reads the issuers whose tokens the platform trusts: a comma-separated list of at most four issuer URLs of at
// most 512 bytes, each https, or http on a loopback host (the tests' forge), with no credentials, query or
// fragment, none twice. The
// word none is an empty list, and unset is GitHub's. A list with any problem trusts nothing, since what is
// trusted is never what a setting that is wrong half-said.
func (l *loader) ci() CI {
	const name = "CI_ISSUERS"
	switch raw := l.get(name); raw {
	case "":
		return CI{Issuers: []string{GitHubIssuer}}
	case "none":
		return CI{}
	default:
		const fix = "name each issuer's https address, or none"
		problems := len(l.problems)
		entries := strings.Split(raw, ",")
		seen := map[string]int{}
		var issuers []string
		for _, entry := range entries {
			entry = strings.TrimSpace(entry)
			if what := ciIssuerProblem(entry); what != "" {
				l.fail(name, what, fix)
				continue
			}
			if seen[entry]++; seen[entry] == 2 {
				l.fail(name, "names "+entry+" twice", "name each issuer once")
				continue
			}
			issuers = append(issuers, entry)
		}
		if len(entries) > maxCIIssuers {
			l.fail(name, fmt.Sprintf("names %d issuers, more than the %d this release trusts", len(entries), maxCIIssuers),
				fmt.Sprintf("name %d at most", maxCIIssuers))
		}
		if len(l.problems) > problems {
			return CI{}
		}
		return CI{Issuers: issuers}
	}
}

// ciIssuerProblem says what is wrong with one issuer of the list, "" when nothing is. It never repeats an entry that
// carries credentials or a query, which may hold a secret.
func ciIssuerProblem(entry string) string {
	parsed, err := url.Parse(entry)
	switch {
	case err != nil || parsed.Hostname() == "":
		// The host name, not the host: https://:443 has a Host and no name, and every exchange of its tokens would fail.
		return "holds an entry that is no URL"
	case parsed.User != nil:
		return "holds an entry that carries credentials"
	case strings.ContainsAny(entry, "?#"):
		return "holds an entry with a query or a fragment"
	case len(entry) > maxCIIssuerBytes:
		return fmt.Sprintf("holds an entry of more than %d bytes", maxCIIssuerBytes)
	case parsed.Scheme != "https" && (parsed.Scheme != "http" || !loopbackHost(parsed.Hostname())):
		return fmt.Sprintf("is %s, which is not https and not on a loopback address", entry)
	}
	return ""
}

func (l *loader) oneOf(name, fallback string, allowed ...string) string {
	value := l.get(name)
	if value == "" {
		return fallback
	}
	for _, a := range allowed {
		if value == a {
			return value
		}
	}
	l.fail(name, fmt.Sprintf("is %q, which is none of %s", value, strings.Join(allowed, ", ")), "set one of "+strings.Join(allowed, ", "))
	return fallback
}
