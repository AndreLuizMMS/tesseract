package cell

import (
	"os"
	"path/filepath"
	"testing"
)

// TestAccountEmail — the login email comes from the account's state file;
// no file or no key reads as empty.
func TestAccountEmail(t *testing.T) {
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	account := filepath.Join(t.TempDir(), ".claude-norven")
	if got := AccountEmail(account); got != "" {
		t.Fatalf("no state file: %q", got)
	}
	if err := os.MkdirAll(account, 0o700); err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(account, ".claude.json")
	if err := os.WriteFile(state, []byte(`{"projects":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := AccountEmail(account); got != "" {
		t.Fatalf("no oauthAccount key: %q", got)
	}
	if err := os.WriteFile(state, []byte(`{"oauthAccount":{"emailAddress":"a@b.co"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := AccountEmail(account); got != "a@b.co" {
		t.Fatalf("email: %q", got)
	}
}
