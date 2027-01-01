package contracts

import "testing"

func TestNewerComparesWithTheNewestReleaseHeld(t *testing.T) {
	c := held(t, "0.18.0")
	for version, want := range map[string]bool{
		"9.0.0":        true,
		"0.19.0":       true,
		"0.18.99":      false,
		"0.18.1":       false,
		"0.18.0":       false,
		"0.17.0":       false,
		"0.19.0-rc.1":  false,
		"latest":       false,
		"":             false,
		"v0.19.0":      false,
		"0.018.0":      false,
		"0.18.0+build": false,
	} {
		if got := c.Newer(version); got != want {
			t.Errorf("Newer(%q) = %v, want %v", version, got, want)
		}
	}
	if (*Contracts)(nil).Newer("9.0.0") {
		t.Error("a platform that holds nothing called 9.0.0 newer, want it unknown")
	}
}

func TestReleasedSaysAVersionIsAReleasesOwn(t *testing.T) {
	for version, want := range map[string]bool{
		"0.18.0": true, "9.0.0": true,
		"0.19.0-rc.1": false, "9.0.0-rc.1": false, "0.18.0+build.1": false, "9.0.0-rc.1+build.1": false,
		"latest": false, "": false,
	} {
		if got := Released(version); got != want {
			t.Errorf("Released(%q) = %v, want %v", version, got, want)
		}
	}
}
