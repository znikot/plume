package ui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	myui "github.com/egoist/mygo/ui"

	"github.com/KevinXC5/plume/internal/mail"
	"github.com/KevinXC5/plume/internal/store"
)

func TestReaderAttachmentClickSelectsWithoutSaving(t *testing.T) {
	m := NewMailModel(nil, true)
	tt := myui.NewTester(BuildAppView(m), 1440, 900)
	tt.Advance(150 * time.Millisecond)

	m.SelectMessage("demo:lin")
	tt.Advance(150 * time.Millisecond)

	const filename = "Q4-Design-System-Tokens-v2.4.pdf"
	if err := tt.Click("附件：" + filename); err != nil {
		t.Fatalf("点击附件卡片失败: %v", err)
	}
	tt.Advance(80 * time.Millisecond)

	msg, att, ok := m.lookupSelectedReaderAttachment()
	if !ok || msg.ID != "demo:lin" || att.Filename != filename {
		t.Fatalf("单击附件后应选中该卡片，实际 ok=%v msg=%q att=%q", ok, msg.ID, att.Filename)
	}
	if title := toastTitle(m); strings.Contains(title, "保存") || strings.Contains(title, "演示附件") {
		t.Fatalf("单击附件不应触发保存或打开，toast=%q", title)
	}

	if err := tt.Hover(filename); err != nil {
		t.Fatalf("悬停附件卡片失败: %v", err)
	}
	tt.Advance(80 * time.Millisecond)
	if _, ok := tt.Find("复制"); !ok {
		t.Fatal("悬停后应出现复制图标按钮")
	}
	if _, ok := tt.Find("保存"); !ok {
		t.Fatal("悬停后应出现保存图标按钮")
	}

	if err := tt.Click("复制"); err != nil {
		t.Fatalf("点击复制图标失败: %v", err)
	}
	tt.Advance(80 * time.Millisecond)
	if got := toastTitle(m); got != "演示附件："+filename+"（连接真实邮箱后可复制文件）" {
		t.Fatalf("复制图标应走复制流程，toast=%q", got)
	}

	m.SelectMessage("demo:linear")
	tt.Advance(80 * time.Millisecond)
	if m.HasReaderAttachmentSelection() {
		t.Fatal("切换邮件后应清空附件选中")
	}

	assertZeroSignalViolations(t, tt)
}

func TestReaderAttachmentDoubleClickAndSpacePreview(t *testing.T) {
	orig := platformOverride
	t.Cleanup(func() { platformOverride = orig })
	platformOverride = "darwin"

	m := NewMailModel(nil, true)
	tt := myui.NewTester(BuildAppView(m), 1440, 900)
	tt.Advance(150 * time.Millisecond)

	m.SelectMessage("demo:lin")
	tt.Advance(150 * time.Millisecond)

	const filename = "Q4-Design-System-Tokens-v2.4.pdf"
	card, ok := tt.Find("附件：" + filename)
	if !ok {
		card, ok = tt.Find(filename)
	}
	if !ok {
		t.Fatal("未找到附件卡片")
	}
	tt.ClickCount(card.Center(), 1)
	tt.ClickCount(card.Center(), 2)
	tt.Advance(80 * time.Millisecond)
	if got := toastTitle(m); got != "演示附件："+filename+"（连接真实邮箱后可直接打开）" {
		t.Fatalf("双击附件应调用系统打开，toast=%q", got)
	}
	if !m.IsReaderAttachmentSelected(mail.Message{ID: "demo:lin"}, mail.Attachment{ID: "att-1", Filename: filename}) {
		t.Fatal("双击打开后应保持该附件选中")
	}

	tt.Key(0, myui.KeySpace)
	tt.Advance(80 * time.Millisecond)
	if got := toastTitle(m); got != "演示附件："+filename+"（连接真实邮箱后可快速预览）" {
		t.Fatalf("macOS 选中附件后空格应触发快速预览，toast=%q", got)
	}

	tt.Key(0, myui.KeyEscape)
	tt.Advance(50 * time.Millisecond)
	if m.HasReaderAttachmentSelection() {
		t.Fatal("Esc 应取消附件选中")
	}

	assertZeroSignalViolations(t, tt)
}

func TestResolveAttachmentLocalPathPrefersSavedThenCache(t *testing.T) {
	st, err := store.New(t.TempDir())
	if err != nil {
		t.Fatalf("store.New failed: %v", err)
	}
	acct := mail.AccountConfig{
		ID:       "acct-attach-preview",
		Provider: mail.ProviderIMAP,
		Email:    "me@example.com",
		Label:    "测试邮箱",
	}
	eng, err := mail.NewEngine(st)
	if err != nil {
		t.Fatalf("NewEngine failed: %v", err)
	}
	t.Cleanup(func() { eng.Close() })

	content := []byte("preview-cache-bytes")
	prov := &attachmentDownloadMockProvider{payload: content}
	eng.SetProviderForTest(acct, prov)

	m := NewMailModel(eng, false)
	msg := mail.Message{
		ID:        acct.ID + ":INBOX\x0044",
		RemoteID:  "INBOX\x0044",
		AccountID: acct.ID,
		Provider:  mail.ProviderIMAP,
	}
	att := mail.Attachment{
		ID:       "part-4",
		Filename: "preview.pdf",
		Size:     int64(len(content)),
	}

	cached, err := m.resolveAttachmentLocalPath(context.Background(), msg, att)
	if err != nil {
		t.Fatalf("resolveAttachmentLocalPath cache failed: %v", err)
	}
	if prov.downloadCount.Load() != 1 {
		t.Fatalf("首次预览应下载到缓存，downloadCount=%d", prov.downloadCount.Load())
	}
	if got, err := os.ReadFile(cached); err != nil || string(got) != string(content) {
		t.Fatalf("缓存文件内容异常: %v %q", err, got)
	}

	saved := filepath.Join(t.TempDir(), att.Filename)
	if err := os.WriteFile(saved, content, 0o644); err != nil {
		t.Fatalf("write saved file: %v", err)
	}
	m.recordSavedAttachmentPath(msg, att, saved)
	got, err := m.resolveAttachmentLocalPath(context.Background(), msg, att)
	if err != nil {
		t.Fatalf("resolveAttachmentLocalPath saved failed: %v", err)
	}
	if got != saved {
		t.Fatalf("已保存路径应优先于缓存，got=%q want=%q", got, saved)
	}
	if prov.downloadCount.Load() != 1 {
		t.Fatalf("命中已保存路径后不应再次下载，downloadCount=%d", prov.downloadCount.Load())
	}
}

func toastTitle(m *MailModel) string {
	ev := m.toastSig.Peek()
	if ev.toast == nil {
		return ""
	}
	return ev.toast.Title
}
