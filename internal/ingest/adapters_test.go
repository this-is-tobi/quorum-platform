package ingest

import (
	"context"
	"testing"

	"github.com/this-is-tobi/quorum-platform/internal/contracts"
)

// Every family of the releases vendored has an adapter that reads its verdicts: a release the manifest
// lists whose family no adapter reads would answer every upload of it with a 500.
func TestEveryVendoredFamilyHasAnAdapter(t *testing.T) {
	held, err := contracts.Load()
	if err != nil {
		t.Fatal(err)
	}
	empty := map[string]any{"kept": []any{}, "discarded": []any{}, "unreviewed": []any{}}

	for _, version := range held.Versions() {
		family := held.Classify(version).Family
		// A document with no verdict asks nothing of the database.
		if err := readFamily(context.Background(), nil, Run{Number: 1, Family: family}, empty); err != nil {
			t.Errorf("quorum %s is of the family %q, which no adapter reads: %v", version, family, err)
		}
	}

	t.Run("a family no adapter reads is an error, never a result half read", func(t *testing.T) {
		if err := readFamily(context.Background(), nil, Run{Number: 1, Family: "v0"}, empty); err == nil {
			t.Error("the family v0 was read, want an error: no adapter reads it")
		}
	})
}
