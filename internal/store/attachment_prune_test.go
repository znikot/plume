package store

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPruneAttachmentsOlderThanKeepsRecentDraftsAndKeepPaths(t *testing.T) {
	st, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	old := now.Add(-31 * 24 * time.Hour)
	recent := now.Add(-10 * 24 * time.Hour)
	cutoff := now.Add(-30 * 24 * time.Hour)

	expired := writeAttachmentCacheFile(t, st, filepath.Join("hash-old", "old.pdf"), old)
	fresh := writeAttachmentCacheFile(t, st, filepath.Join("hash-new", "new.pdf"), recent)
	kept := writeAttachmentCacheFile(t, st, filepath.Join("hash-keep", "kept.pdf"), old)
	draft := writeAttachmentCacheFile(t, st, filepath.Join("drafts", "proposal.pdf"), old)

	removed, err := st.PruneAttachmentsOlderThan(cutoff, map[string]bool{kept: true})
	if err != nil {
		t.Fatalf("PruneAttachmentsOlderThan: %v", err)
	}
	if removed != 1 {
		t.Fatalf("removed=%d, want 1", removed)
	}
	if _, err := os.Stat(expired); !os.IsNotExist(err) {
		t.Fatal("超过保留期的附件下载缓存应被删除")
	}
	if _, err := os.Stat(filepath.Join(st.AttachmentsDir(), "hash-old")); !os.IsNotExist(err) {
		t.Fatal("清空后的哈希目录应被删除")
	}
	for _, path := range []string{fresh, kept, draft} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("应保留 %s: %v", path, err)
		}
	}
}

func TestPruneAttachmentsOlderThanMissingDir(t *testing.T) {
	st, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	removed, err := st.PruneAttachmentsOlderThan(time.Now(), nil)
	if err != nil {
		t.Fatalf("缺失目录不应失败: %v", err)
	}
	if removed != 0 {
		t.Fatalf("removed=%d, want 0", removed)
	}
}

func writeAttachmentCacheFile(t *testing.T, st *Store, rel string, mod time.Time) string {
	t.Helper()
	path := filepath.Join(st.AttachmentsDir(), rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("cache"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, mod, mod); err != nil {
		t.Fatal(err)
	}
	return path
}
