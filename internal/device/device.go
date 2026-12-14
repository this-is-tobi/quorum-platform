// Package device is the sign-in of a terminal that no browser reaches, as RFC 8628 writes it, run by the platform: the
// terminal asks for a code, shows it, and a person who is signed in at the platform types it on the project's page and
// allows it. The terminal then asks the token service for the token of the sign-in, which is the person's, for that
// project (the device grant is in package tokens). What the platform keeps of a code is its hash, as for a session or a
// submit token, and no log says one.
package device

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

const (
	// Alphabet is the twenty letters a user code is written in: the consonants, with no vowel, so that no code spells a word,
	// and none that is mistaken for another, which a person reads from a terminal and types on a keyboard.
	Alphabet = "BCDFGHJKLMNPQRSTVWXZ"

	// CodeLifetime is how long a sign-in waits for a person, from the start: the code is a secret for these ten minutes and
	// none after.
	CodeLifetime = 10 * time.Minute

	// Interval is the seconds a terminal waits between two polls, which the start tells it and a poll that is too soon makes longer.
	Interval = 5

	// MaxWrongCodes is how many wrong codes one person types in ten minutes before the platform stops reading what they type.
	MaxWrongCodes = 5

	// wrongCodeWindow is how long a wrong code is held against the person who typed it.
	wrongCodeWindow = 10 * time.Minute

	// codeLetters is the letters of a user code: 20 to the 8th is 2.6 * 10^10, which five wrong tries in ten minutes of one
	// person, and ten minutes of life, leave out of any reach.
	codeLetters = 8

	// keepEnded is how long a sign-in that ended is kept, as a submit token is: for what a person who reads a log looks for.
	keepEnded = time.Hour
)

// NewUserCode is a user code drawn at random: eight letters of the alphabet, as they are shown, two groups of four, and as
// they are kept, with no dash. Every letter is as likely as any other: a byte is taken only when it falls in the largest
// multiple of twenty a byte holds, so that no letter is favoured by the remainder.
func NewUserCode() (display, normalized string, err error) {
	letters := make([]byte, 0, codeLetters)
	draw := make([]byte, 2*codeLetters)
	const fair = 256 - 256%len(Alphabet)
	for len(letters) < codeLetters {
		if _, err := rand.Read(draw); err != nil {
			return "", "", fmt.Errorf("drawing a user code: %w", err)
		}
		for _, b := range draw {
			if int(b) < fair && len(letters) < codeLetters {
				letters = append(letters, Alphabet[int(b)%len(Alphabet)])
			}
		}
	}
	normalized = string(letters)
	return normalized[:codeLetters/2] + "-" + normalized[codeLetters/2:], normalized, nil
}

// Normalize is the user code a person typed, as the platform keeps its hash of: upper case, with the dashes and the spaces a
// person writes between the groups taken away, and false for anything that is not eight letters of the alphabet. The upper
// case is ASCII's alone: a letter of another script that Unicode upper-cases to one of ours is none of ours.
func Normalize(typed string) (string, bool) {
	letters := make([]byte, 0, codeLetters)
	for i := range len(typed) {
		c := typed[i]
		switch {
		case c == '-' || c == ' ' || c == '\t' || c == '\r' || c == '\n':
			continue
		case 'a' <= c && c <= 'z':
			c -= 'a' - 'A'
		}
		if strings.IndexByte(Alphabet, c) < 0 || len(letters) == codeLetters {
			return "", false
		}
		letters = append(letters, c)
	}
	return string(letters), len(letters) == codeLetters
}

// hashOf is what the database keeps of a normalized user code: its SHA-256.
func hashOf(normalized string) []byte {
	sum := sha256.Sum256([]byte(normalized))
	return sum[:]
}

// VerificationURI is the page of the project that a person opens to type a code: the platform's address, the project's path
// and the page of devices. It is built in this one place, and a slug that has a character a path cannot hold is escaped.
func VerificationURI(publicURL, slug string) (string, error) {
	return url.JoinPath(publicURL, "projects", slug, "device")
}

// Sweep deletes the sign-ins that ended more than an hour before now, in the caller's transaction. A sign-in that ended is
// never found as one that waits, so this only keeps the table small.
func Sweep(ctx context.Context, q *db.Queries, now time.Time) error {
	_, err := q.DeleteEndedDeviceLogins(ctx, now.Add(-keepEnded))
	return err
}

// wrongCodes counts the wrong codes each person types, in memory and for this server alone: a person's tries are counted at
// the server that reads them, so that the limit of a platform of several is five a server, which the page says. The key is
// the person and not their session, since a session is one a person starts at will.
type wrongCodes struct {
	mu sync.Mutex
	// tries are the times of a person's tries within the window, oldest first: a try that is right is given back.
	tries map[uuid.UUID][]time.Time
	// sweptAt is when the persons whose tries all ended were last dropped.
	sweptAt time.Time
}

func newWrongCodes() *wrongCodes { return &wrongCodes{tries: map[uuid.UUID][]time.Time{}} }

// try reserves one of a person's five tries, and says when the next is free when the five are held. Every try is reserved
// before it is read, so that tries made at once are counted one by one and a burst reads no more than five: the right one is
// given back when it is read.
func (w *wrongCodes) try(person uuid.UUID, now time.Time) (ok bool, wait time.Duration) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.sweep(now)
	held := w.live(person, now)
	if len(held) >= MaxWrongCodes {
		return false, held[0].Add(wrongCodeWindow).Sub(now)
	}
	w.tries[person] = append(held, now)
	return true, 0
}

// refund gives back the try made at the time, for a code that was right or a request that read no code.
func (w *wrongCodes) refund(person uuid.UUID, at time.Time) {
	w.mu.Lock()
	defer w.mu.Unlock()
	held := w.tries[person]
	if i := slices.IndexFunc(held, at.Equal); i >= 0 {
		held = slices.Delete(held, i, i+1)
	}
	if len(held) == 0 {
		delete(w.tries, person)
		return
	}
	w.tries[person] = held
}

// live is the tries of a person that are not ten minutes old, which it keeps and the ones that are it forgets.
func (w *wrongCodes) live(person uuid.UUID, now time.Time) []time.Time {
	held := slices.DeleteFunc(w.tries[person], func(at time.Time) bool { return !now.Before(at.Add(wrongCodeWindow)) })
	if len(held) == 0 {
		delete(w.tries, person)
		return nil
	}
	w.tries[person] = held
	return held
}

// sweep drops the persons whose tries have all ended, once in ten minutes, so that the memory holds the people who typed a wrong
// code in the last twenty minutes and no one else.
func (w *wrongCodes) sweep(now time.Time) {
	if now.Sub(w.sweptAt) < wrongCodeWindow {
		return
	}
	w.sweptAt = now
	for person := range w.tries {
		w.live(person, now)
	}
}
