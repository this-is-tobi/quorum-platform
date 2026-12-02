package authn

// The tests live in package authn_test, which the server's package is imported into,
// so what they need of the sign-in's insides is named here.

// NormalizeCode is how a typed code is read: its characters, or false when it is no code.
func NormalizeCode(typed string) (string, bool) { return normalizeCode(typed) }
