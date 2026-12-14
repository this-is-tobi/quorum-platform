// Package identity holds what the platform says of whether two findings are one.
//
// A finding is what a fingerprint names, and a fingerprint is the hash of the code a finding cites: a finding
// that did not move keeps it, and one whose row was edited has another. So an edit that a person reads as the same
// finding shows up as a new one, and the platform asks about it instead of deciding: the new finding is proposed
// as possibly the same as an older one that has the same coarse key, its profile, file, category and function.
//
// A coarse match only proposes. The new finding is undecided and unsuppressed whatever the older one is, and
// nothing merges or inherits a decision until a person confirms it (T28 of the threat model): a result is a claim, and
// a crafted one must not be able to take on the standing of a finding a person decided.
package identity
