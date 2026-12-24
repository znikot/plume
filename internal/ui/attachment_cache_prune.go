package ui

import (
	"errors"
	"log"
	"os"
	"time"

	"github.com/KevinXC5/plume/internal/mail"
)

const (
	attachmentCachePruneInitialDelay = 1500 * time.Millisecond
	attachmentCachePruneInterval     = 24 * time.Hour
	attachmentCachePruneStateFile    = "attachment-cache-prune.json"
)

type attachmentCachePruneState struct {
	LastPrunedAt time.Time `json:"lastPrunedAt"`
}

// StartAttachmentCachePruneLoop 参考更新检查：启动后按到期时间清理一次过期附件下载缓存，之后每天执行一次。
// AI-generated: 每天清理超过 30 天的附件下载缓存。
// AI-generated since: 2026-12-24
func (m *MailModel) StartAttachmentCachePruneLoop() {
	if m == nil || m.engine == nil || m.engine.Store() == nil {
		return
	}
	go func() {
		timer := time.NewTimer(m.nextAttachmentCachePruneDelay(time.Now()))
		defer timer.Stop()
		for {
			select {
			case <-m.stopCh:
				return
			case <-timer.C:
				m.runAttachmentCachePrune(time.Now())
				timer.Reset(attachmentCachePruneInterval)
			}
		}
	}()
}

func (m *MailModel) nextAttachmentCachePruneDelay(now time.Time) time.Duration {
	return attachmentCachePruneDelay(now, m.loadAttachmentCachePruneAt())
}

func attachmentCachePruneDelay(now, last time.Time) time.Duration {
	if last.IsZero() || last.After(now) {
		return attachmentCachePruneInitialDelay
	}
	next := last.Add(attachmentCachePruneInterval)
	if !next.After(now) {
		return attachmentCachePruneInitialDelay
	}
	return next.Sub(now)
}

func (m *MailModel) runAttachmentCachePrune(now time.Time) {
	if m == nil || m.engine == nil {
		return
	}
	removed, err := m.engine.PruneExpiredAttachmentCache(now)
	if err != nil {
		log.Printf("[cache] 清理过期附件下载缓存失败: %v", err)
		return
	}
	if saveErr := m.saveAttachmentCachePruneAt(now); saveErr != nil {
		log.Printf("[cache] 记录附件下载缓存清理时间失败: %v", saveErr)
	}
	if removed > 0 {
		log.Printf("[cache] 已清理 %d 个超过 %d 天的附件下载缓存", removed, int(mail.AttachmentCacheMaxAge.Hours()/24))
		m.dispatch(func() { m.RefreshLocalStorageStats() })
	}
}

func (m *MailModel) loadAttachmentCachePruneAt() time.Time {
	if m == nil || m.engine == nil || m.engine.Store() == nil {
		return time.Time{}
	}
	var state attachmentCachePruneState
	err := m.engine.Store().LoadJSON(attachmentCachePruneStateFile, &state)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			log.Printf("[cache] 读取附件下载缓存清理时间失败: %v", err)
		}
		return time.Time{}
	}
	return state.LastPrunedAt
}

func (m *MailModel) saveAttachmentCachePruneAt(at time.Time) error {
	if m == nil || m.engine == nil || m.engine.Store() == nil {
		return nil
	}
	return m.engine.Store().SaveJSON(attachmentCachePruneStateFile, attachmentCachePruneState{LastPrunedAt: at})
}
