package authn

import "crypto/sha256"

// SubmitTokenPrefix begins every submit token, so that a person who finds one in a log, or a scanner that reads a
// repository, knows what it is. The token service makes them and the bearer reads them; both name them here, since
// authn imports no feature package.
const SubmitTokenPrefix = "qps_"

// SubmitTokenSecretBytes is the randomness of a submit token, 256 bits: what the token service makes and the bearer's
// shape check reads back.
const SubmitTokenSecretBytes = 32

// HashSubmitToken is what the database keeps of a submit token: its SHA-256, which is all a lookup needs, since the
// token is 256 random bits and no one guesses it from a hash.
func HashSubmitToken(raw string) []byte {
	sum := sha256.Sum256([]byte(raw))
	return sum[:]
}
