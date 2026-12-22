package store

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadOAuthClientFromBundle(t *testing.T) {
	root := t.TempDir()
	res := filepath.Join(root, "resources")
	if err := os.MkdirAll(res, 0o755); err != nil {
		t.Fatal(err)
	}
	const wantID = "bundle-client-id-test"
	payload := `{"client_id":"bundle-client-id-test","client_secret":""}`
	if err := os.WriteFile(filepath.Join(res, oauthOutlookBundleFile), []byte(payload), 0o600); err != nil {
		t.Fatal(err)
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)
	t.Cleanup(func() { _ = os.Chdir(wd) })

	id, sec := loadOAuthClientFromBundle(oauthOutlookBundleFile)
	if id != wantID || sec != "" {
		t.Fatalf("got id=%q sec=%q", id, sec)
	}
}