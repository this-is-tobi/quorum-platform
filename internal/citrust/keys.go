package citrust

import (
	"context"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/go-jose/go-jose/v4"

	"github.com/this-is-tobi/quorum-platform/internal/config"
)

// fetchTimeout bounds one fetch of an issuer's documents, however many callers wait on it, and whatever the client
// the verifier was given says. It is a variable for a test to shorten, and is read once, as a verifier is made.
var fetchTimeout = 10 * time.Second

var (
	errFetchEnded    = errors.New("the fetch ended without an answer")
	errFetchPanicked = errors.New("the fetch failed unexpectedly")
)

// issuerKeys is what the platform knows of one issuer's keys: its discovery, kept for KeepDiscovery, and the
// RSA keys of its key set by key ID, kept until a token names one that is not among them.
//
// The documents are fetched by one goroutine of their own, which the callers that need them wait on. A caller
// waits with its own context, and the fetch runs under the platform's: a caller that gives up leaves the others
// their keys, and the mutex is held to read and write the state, never across a request.
type issuerKeys struct {
	issuer  string
	client  *http.Client
	clock   func() time.Time
	timeout time.Duration

	// waiting counts the callers inside await, so that a test can tell they share a fetch.
	waiting atomic.Int32

	mu           sync.Mutex
	discovered   bool
	discoveredAt time.Time
	jwksURI      string
	keys         map[string]*rsa.PublicKey
	// refreshedAt is when a key ID the platform did not know last made it read the key set again, and failedAt
	// when a fetch last failed: both are measured against RefreshEvery, and failedAt is cleared by a fetch that
	// works.
	refreshedAt, failedAt time.Time
	inflight              *flight
}

// flight is a fetch that callers wait on: err is set before done closes.
type flight struct {
	done chan struct{}
	err  error
}

func newIssuerKeys(issuer string, client *http.Client, clock func() time.Time) *issuerKeys {
	return &issuerKeys{issuer: issuer, client: client, clock: clock, timeout: fetchTimeout}
}

// key is the key of the key ID, nil when the issuer's key set, as fresh as the rules below allow, holds no such
// key, and ErrUnavailable when the issuer's documents could not be had.
//
// A key the platform holds is served at once while the discovery is kept. A key ID it does not hold makes the key
// set read again, once for every caller that needs it, and not again for RefreshEvery: a stream of tokens with
// made-up key IDs makes one fetch a minute, whatever its rate. A fetch that fails is not tried again for
// RefreshEvery either, and until then nothing that needs a fetch is answered.
func (k *issuerKeys) key(ctx context.Context, kid string) (*rsa.PublicKey, error) {
	waited := false
	for {
		k.mu.Lock()
		now := k.clock()
		fresh := k.discovered && now.Sub(k.discoveredAt) < KeepDiscovery
		if fresh {
			if key, known := k.keys[kid]; known {
				k.mu.Unlock()
				return key, nil
			}
			if waited {
				// A fetch this caller waited on has just read the key set, and the key is not in it.
				k.mu.Unlock()
				return nil, nil
			}
		}
		f := k.inflight
		if f == nil {
			switch {
			case !k.failedAt.IsZero() && now.Sub(k.failedAt) < RefreshEvery:
				k.mu.Unlock()
				return nil, fmt.Errorf("%w: a fetch of the keys of %s failed less than %s ago", ErrUnavailable, k.issuer, RefreshEvery)
			case fresh && !k.refreshedAt.IsZero() && now.Sub(k.refreshedAt) < RefreshEvery:
				k.mu.Unlock()
				return nil, nil
			}
			f = &flight{done: make(chan struct{})}
			k.inflight = f
			go k.fetch(context.WithoutCancel(ctx), f, fresh)
		}
		k.mu.Unlock()

		if err := k.await(ctx, f); err != nil {
			return nil, err
		}
		waited = true
	}
}

// await waits for the fetch, or for the caller's context to end.
func (k *issuerKeys) await(ctx context.Context, f *flight) error {
	k.waiting.Add(1)
	defer k.waiting.Add(-1)
	select {
	case <-f.done:
		return f.err
	case <-ctx.Done():
		return fmt.Errorf("%w: the caller stopped waiting for the keys of %s: %w", ErrUnavailable, k.issuer, ctx.Err())
	}
}

// fetch reads the issuer's documents: the discovery and the key set, or the key set alone when only a refresh is
// wanted, and records what it found, or that it failed, before it wakes the callers.
//
// It is a goroutine of its own, so the server's recovery of a panic does not reach it, and what it reads is an
// issuer's bytes: a panic in reading them must end this fetch as a failed one, which the deferred record below
// does, and not the process. What a panic said is dropped, since it may quote what was being read. Nor does a fetch
// that ends in any other way, runtime.Goexit say, leave the callers waiting: it records a failure too.
func (k *issuerKeys) fetch(ctx context.Context, f *flight, refreshOnly bool) {
	ctx, cancel := context.WithTimeout(ctx, k.timeout)
	defer cancel()
	k.mu.Lock()
	jwksURI := k.jwksURI
	k.mu.Unlock()

	var keys map[string]*rsa.PublicKey
	err := errFetchEnded
	defer func() {
		if recover() != nil {
			keys, err = nil, errFetchPanicked
		}
		k.finish(f, refreshOnly, jwksURI, keys, err)
	}()
	jwksURI, keys, err = k.read(ctx, refreshOnly, jwksURI)
}

// read is the documents a fetch is for: the key set's address, from the discovery unless only a refresh is wanted,
// and the keys.
func (k *issuerKeys) read(ctx context.Context, refreshOnly bool, jwksURI string) (string, map[string]*rsa.PublicKey, error) {
	if !refreshOnly {
		var err error
		if jwksURI, err = k.discover(ctx); err != nil {
			return "", nil, err
		}
	}
	keys, err := k.readKeys(ctx, jwksURI)
	return jwksURI, keys, err
}

// finish keeps what a fetch found, or that it failed, ends the flight and wakes everyone waiting on it. The error is
// set and the flight cleared under the lock before the channel closes, so that no waiter reads a flight that is
// not over.
func (k *issuerKeys) finish(f *flight, refreshOnly bool, jwksURI string, keys map[string]*rsa.PublicKey, err error) {
	now := k.clock()
	k.mu.Lock()
	if err != nil {
		k.failedAt = now
		err = fmt.Errorf("%w: %w", ErrUnavailable, err)
	} else {
		k.failedAt = time.Time{}
		k.jwksURI, k.keys = jwksURI, keys
		if refreshOnly {
			k.refreshedAt = now
		} else {
			k.discovered, k.discoveredAt = true, now
		}
	}
	f.err = err
	k.inflight = nil
	k.mu.Unlock()
	close(f.done)
}

// discover reads the issuer's discovery document and returns the address of its key set, which must be on the
// issuer's own host.
func (k *issuerKeys) discover(ctx context.Context) (string, error) {
	body, err := k.get(ctx, strings.TrimSuffix(k.issuer, "/")+"/.well-known/openid-configuration")
	if err != nil {
		return "", fmt.Errorf("the discovery of %s: %w", k.issuer, err)
	}
	var document struct {
		Issuer  string `json:"issuer"`
		JWKSURI string `json:"jwks_uri"`
	}
	if err := json.Unmarshal(body, &document); err != nil {
		return "", fmt.Errorf("the discovery of %s is no JSON object", k.issuer)
	}
	if document.Issuer != k.issuer {
		return "", fmt.Errorf("the discovery of %s names another issuer", k.issuer)
	}
	if err := k.checkKeySetAddress(document.JWKSURI); err != nil {
		return "", fmt.Errorf("the discovery of %s: %w", k.issuer, err)
	}
	return document.JWKSURI, nil
}

// checkKeySetAddress holds the key set to the issuer's own host, and to https: http only where the issuer itself
// is http on a loopback address, which is the tests' forge.
func (k *issuerKeys) checkKeySetAddress(address string) error {
	issuer, err := url.Parse(k.issuer)
	if err != nil {
		return errors.New("the issuer is no address")
	}
	keys, err := url.Parse(address)
	switch {
	case err != nil || keys.Host == "" || keys.User != nil || keys.Fragment != "":
		return errors.New("jwks_uri is no address of a key set")
	case !strings.EqualFold(keys.Host, issuer.Host):
		return errors.New("jwks_uri is on another host than the issuer")
	case keys.Scheme == "https":
		return nil
	case keys.Scheme == "http" && issuer.Scheme == "http" && config.LoopbackHost(keys.Hostname()):
		return nil
	default:
		return errors.New("jwks_uri is not https")
	}
}

// readKeys reads the key set at address and keeps the keys the platform verifies with.
func (k *issuerKeys) readKeys(ctx context.Context, address string) (map[string]*rsa.PublicKey, error) {
	body, err := k.get(ctx, address)
	if err != nil {
		return nil, fmt.Errorf("the key set of %s: %w", k.issuer, err)
	}
	keys, err := parseKeys(body)
	if err != nil {
		return nil, fmt.Errorf("the key set of %s %w", k.issuer, err)
	}
	return keys, nil
}

// get reads a document of the issuer: an answer of 200 of at most MaxDocument bytes. The client follows no
// redirect, so an answer of 3xx is no document.
func (k *issuerKeys) get(ctx context.Context, address string) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, errors.New("is no address")
	}
	request.Header.Set("Accept", "application/json")
	response, err := k.client.Do(request)
	if err != nil {
		return nil, err
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("answered %d", response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, MaxDocument+1))
	if err != nil {
		return nil, err
	}
	if len(body) > MaxDocument {
		return nil, fmt.Errorf("is over %d bytes", MaxDocument)
	}
	return body, nil
}

// parseKeys is the keys of a key set the platform verifies with: RSA keys of 2048 to 4096 bits that say they sign
// (a use of sig or none) with RS256 (an alg of RS256 or none), each under a key ID of its own. A key of another
// kind or size, or meant for another use, is left out (the cost of a check grows with the modulus, and an issuer
// that publishes a huge one would make each token that names it cost seconds). go-jose drops a key over 4096 bits
// before this sees it, and the bound is held here as well, so that it stays if go-jose's moves. A set of more than
// MaxKeys keys, or that names a key ID twice, is refused whole, since it is not one the platform can tell the keys
// of apart.
func parseKeys(body []byte) (map[string]*rsa.PublicKey, error) {
	var set struct {
		Keys []json.RawMessage `json:"keys"`
	}
	if err := json.Unmarshal(body, &set); err != nil {
		return nil, errors.New("is no key set")
	}
	if len(set.Keys) > MaxKeys {
		return nil, fmt.Errorf("lists more than %d keys", MaxKeys)
	}
	keys := make(map[string]*rsa.PublicKey, len(set.Keys))
	for _, raw := range set.Keys {
		var key jose.JSONWebKey
		if json.Unmarshal(raw, &key) != nil {
			continue
		}
		public, isRSA := key.Key.(*rsa.PublicKey)
		if !isRSA || key.KeyID == "" || public.N.BitLen() < minRSABits || public.N.BitLen() > maxRSABits ||
			(key.Use != "" && key.Use != "sig") || (key.Algorithm != "" && key.Algorithm != string(jose.RS256)) {
			continue
		}
		if _, twice := keys[key.KeyID]; twice {
			return nil, errors.New("names a key ID twice")
		}
		keys[key.KeyID] = public
	}
	return keys, nil
}
