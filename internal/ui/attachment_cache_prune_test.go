package ui

import (
	"testing"
	"time"
)

func TestAttachmentCachePruneSchedule(t *testing.T) {
	if attachmentCachePruneInterval != 24*time.Hour {
		t.Fatalf("附件下载缓存清理周期应为每天一次，实际=%v", attachmentCachePruneInterval)
	}
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	if got := attachmentCachePruneDelay(now, time.Time{}); got != attachmentCachePruneInitialDelay {
		t.Fatalf("首次启动应短延迟后清理，实际=%v", got)
	}
	if got := attachmentCachePruneDelay(now, now.Add(-25*time.Hour)); got != attachmentCachePruneInitialDelay {
		t.Fatalf("距上次清理已超过一天应尽快执行，实际=%v", got)
	}
	last := now.Add(-2 * time.Hour)
	if got := attachmentCachePruneDelay(now, last); got != 22*time.Hour {
		t.Fatalf("未满一天应等到满 24 小时，实际=%v", got)
	}
}
