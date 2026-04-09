package version

import "testing"

func TestCommitDefaultEmpty(t *testing.T) {
	// Without ldflags, Commit should be the zero value.
	if Commit != "" {
		t.Fatalf("expected empty default Commit, got %q", Commit)
	}
}
