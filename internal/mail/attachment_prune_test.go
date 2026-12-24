package mail

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/KevinXC5/plume/internal/store"
)

func TestPruneExpiredAttachmentCacheKeepsOldDraftAttachment(t *testing.T) {
	st, err := store.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	acct := AccountConfig{ID: "draft-prune", Provider: ProviderIMAP, Email: "test@example.com"}
	if err = st.SaveJSON("accounts.json", []AccountConfig{acct}); err != nil {
		t.Fatal(err)
	}
	eng, err := NewEngine(st)
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	old := now.Add(-40 * 24 * time.Hour)
	draftPath := filepath.Join(st.AttachmentsDir(), "hash-draft", "proposal.pdf")
	previewPath := filepath.Join(st.AttachmentsDir(), "hash-old", "preview.pdf")
	for _, item := range []struct {
		path string
		body string
	}{
		{draftPath, "draft"},
		{previewPath, "preview"},
	} {
		if err = os.MkdirAll(filepath.Dir(item.path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(item.path, []byte(item.body), 0o600); err != nil {
			t.Fatal(err)
		}
		if err = os.Chtimes(item.path, old, old); err != nil {
			t.Fatal(err)
		}
	}

	eng.mu.Lock()
	eng.messages[acct.ID] = []Message{{
		ID:        acct.ID + ":draft",
		AccountID: acct.ID,
		RemoteID:  localDraftPrefix + "1",
		Attachments: []Attachment{{
			Filename:  "proposal.pdf",
			LocalPath: draftPath,
		}},
	}}
	eng.mu.Unlock()

	removed, err := eng.PruneExpiredAttachmentCache(now)
	if err != nil {
		t.Fatalf("PruneExpiredAttachmentCache: %v", err)
	}
	if removed != 1 {
		t.Fatalf("removed=%d, want 1", removed)
	}
	if _, err = os.Stat(previewPath); !os.IsNotExist(err) {
		t.Fatal("过期预览缓存应删除")
	}
	if data, err := os.ReadFile(draftPath); err != nil || string(data) != "draft" {
		t.Fatal("本地草稿附件应保留")
	}
}
