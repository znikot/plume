package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/KevinXC5/plume/internal/mail"
	"github.com/KevinXC5/plume/internal/store"
	myui "github.com/egoist/mygo/ui"
)

func countSub(s, sub string) int { return strings.Count(s, sub) }

func TestHTMLSignatureSavedAndInsertedIntoComposeEditor(t *testing.T) {
	m := NewMailModel(nil, true)
	tt := myui.NewTester(BuildAppView(m), 1440, 900)
	tt.Advance(200 * time.Millisecond)
	accts := m.accounts.Peek()
	if len(accts) < 2 {
		t.Fatal("演示模式应至少包含 2 个账号")
	}
	a, b := accts[0], accts[1]

	m.OpenSignatureSettings(a.ID)
	tt.Advance(100 * time.Millisecond)
	if !tt.HasText("可视化") || !tt.HasText("源码") {
		if m.signatureEditorCapable {
			t.Fatal("签名编辑区应提供可视化和源码切换")
		}
	}
	m.signatureSourceMode.Set(true)
	m.signatureText.Set(`<p><b>Alex Chen</b></p><p><a href="https://example.com">example.com</a></p><script>alert(1)</script>`)
	m.SaveSignature()
	tt.Advance(100 * time.Millisecond)
	cfg, ok := m.AccountSignatureFor(a.ID)
	if !ok || !cfg.IsHTML() || !strings.Contains(cfg.HTML, "<b>Alex Chen</b>") || strings.Contains(cfg.HTML, "<script") {
		t.Fatalf("应保存净化后的 HTML 签名，实际=%+v", cfg)
	}
	if !strings.Contains(cfg.Text, "Alex Chen") {
		t.Fatalf("应同时保存纯文本版本，实际=%q", cfg.Text)
	}

	m.OpenSignatureSettings(b.ID)
	m.signatureSourceMode.Set(true)
	m.signatureText.Set(`<p><i>Bob</i></p>`)
	m.SaveSignature()
	m.settingsOpen.Set(false)

	m.activeAccountID.Set(a.ID)
	m.OpenCompose("partner@example.com", "主题", "正文内容")
	tt.Advance(100 * time.Millisecond)
	html := m.composeBodyHTML.Peek()
	if countSub(html, mail.ComposeSignatureAttr) != 1 || !strings.Contains(html, "<b>Alex Chen</b>") {
		t.Fatalf("开启签名时正文编辑器应包含一个 HTML 签名块，实际=%q", html)
	}
	if strings.Index(html, "正文内容") > strings.Index(html, mail.ComposeSignatureAttr) {
		t.Fatal("签名应位于正文之后")
	}

	// 在写信中修改签名，只影响当前邮件
	edited := strings.Replace(html, "Alex Chen", "Alex Edited", 1)
	m.composeBodyHTML.Set(edited)
	m.composeBody.Set(strings.Replace(m.composeBody.Peek(), "Alex Chen", "Alex Edited", 1))
	m.composeFallbackPlain = m.composeBody.Peek()
	if cfg, _ := m.AccountSignatureFor(a.ID); !strings.Contains(cfg.HTML, "Alex Chen") || strings.Contains(cfg.HTML, "Alex Edited") {
		t.Fatalf("写信中修改签名不应改变设置中的签名，实际=%q", cfg.HTML)
	}

	m.ToggleComposeSignatureInline()
	if mail.ComposeHTMLHasBlock(m.composeBodyHTML.Peek(), mail.ComposeSignatureAttr) {
		t.Fatalf("关闭签名后应移除签名块，实际=%q", m.composeBodyHTML.Peek())
	}
	m.ToggleComposeSignatureInline()
	if countSub(m.composeBodyHTML.Peek(), mail.ComposeSignatureAttr) != 1 || !strings.Contains(m.composeBodyHTML.Peek(), "Alex Chen") {
		t.Fatalf("再次开启应重新插入设置中的签名，实际=%q", m.composeBodyHTML.Peek())
	}

	m.SelectComposeAccount(b.ID)
	html = m.composeBodyHTML.Peek()
	if countSub(html, mail.ComposeSignatureAttr) != 1 || !strings.Contains(html, "Bob") || strings.Contains(html, "Alex Chen") {
		t.Fatalf("切换发件人后应只保留新账号的签名，实际=%q", html)
	}
	if !strings.Contains(html, "正文内容") {
		t.Fatal("切换发件人应保留用户正文")
	}

	m.SendComposedEmail(false)
	tt.Advance(150 * time.Millisecond)
	sent := m.messages.Peek()[0]
	if countSub(sent.BodyHTML, "Bob") != 1 || strings.Contains(sent.BodyHTML, "data-plume-signature") {
		t.Fatalf("发出的邮件应只包含一次签名且不带标记，实际=%q", sent.BodyHTML)
	}
	assertZeroSignalViolations(t, tt)
}

func TestIntegratedQuoteToggleAndDraftRoundTrip(t *testing.T) {
	m := NewMailModel(nil, true)
	tt := myui.NewTester(BuildAppView(m), 1440, 900)
	tt.Advance(200 * time.Millisecond)
	acct := m.accounts.Peek()[0]
	m.OpenSignatureSettings(acct.ID)
	m.signatureSourceMode.Set(true)
	m.signatureText.Set("<p>签名甲</p>")
	m.SaveSignature()
	m.settingsOpen.Set(false)

	orig := mail.Message{
		ID: "quote-1", AccountID: acct.ID, Provider: mail.ProviderDemo,
		FromName: "产品团队", FromEmail: "team@example.com", To: []string{"me@example.com"},
		Subject: "周报", BodyText: "指标 593.61",
		BodyHTML:   `<html><head><style>table{border-collapse:collapse}</style></head><body><table><tr><td>593.61</td></tr></table></body></html>`,
		Date:       time.Now(),
		FolderRole: mail.RoleInbox, FolderIDs: []string{"INBOX"},
	}
	m.messages.Set([]mail.Message{orig})
	m.SelectMessage(orig.ID)
	m.OpenReplyCompose("回复", "收到")
	tt.Advance(100 * time.Millisecond)

	html := m.composeBodyHTML.Peek()
	sigAt := strings.Index(html, mail.ComposeSignatureAttr)
	quoteAt := strings.Index(html, mail.ComposeQuoteAttr)
	if sigAt < 0 || quoteAt < 0 || sigAt > quoteAt {
		t.Fatalf("回复正文编辑器应按正文、签名、引用原文的顺序排列，实际=%q", html)
	}
	if !strings.Contains(html, "<table>") || !strings.Contains(html, "border-left") {
		t.Fatalf("引用块应保留表格和引用样式，实际=%q", html)
	}

	m.SetComposeIncludeQuote(false)
	if mail.ComposeHTMLHasBlock(m.composeBodyHTML.Peek(), mail.ComposeQuoteAttr) {
		t.Fatal("关闭附带原文后应移除引用块")
	}
	m.SetComposeIncludeQuote(true)
	if countSub(m.composeBodyHTML.Peek(), mail.ComposeQuoteAttr+`="1"`) != 1 || !strings.Contains(m.composeBodyHTML.Peek(), "<table>") {
		t.Fatalf("再次开启附带原文应恢复引用块，实际=%q", m.composeBodyHTML.Peek())
	}

	m.composeTo.Set("team@example.com")
	m.SendComposedEmail(true)
	tt.Advance(150 * time.Millisecond)
	var draft *mail.Message
	for _, msg := range m.messages.Peek() {
		if msg.FolderRole == mail.RoleDrafts {
			cp := msg
			draft = &cp
			break
		}
	}
	if draft == nil {
		t.Fatal("应保存草稿")
	}
	if countSub(draft.BodyHTML, mail.ComposeSignatureAttr+`="1"`) != 1 || countSub(draft.BodyHTML, mail.ComposeQuoteAttr+`="1"`) != 1 {
		t.Fatalf("草稿应保留各一个签名块和引用块的标记，实际=%q", draft.BodyHTML)
	}

	m.OpenDraftCompose(*draft)
	tt.Advance(100 * time.Millisecond)
	if !m.composeSigEnabled.Peek() || !m.composeIncludeQuote.Peek() {
		t.Fatalf("重新打开带标记的草稿应恢复签名和附带原文状态，sig=%v quote=%v", m.composeSigEnabled.Peek(), m.composeIncludeQuote.Peek())
	}
	if countSub(m.composeBodyHTML.Peek(), mail.ComposeSignatureAttr+`="1"`) != 1 || countSub(m.composeBodyHTML.Peek(), "<table>") != 1 {
		t.Fatalf("重新打开草稿不应重复签名或引用，实际=%q", m.composeBodyHTML.Peek())
	}
	if !strings.Contains(m.composeBodyHTML.Peek(), "border-collapse") {
		t.Fatalf("重新打开草稿应保留引用原文样式，实际=%q", m.composeBodyHTML.Peek())
	}
	m.ToggleComposeSignatureInline()
	if mail.ComposeHTMLHasBlock(m.composeBodyHTML.Peek(), mail.ComposeSignatureAttr) {
		t.Fatal("草稿中应能关闭签名并移除签名块")
	}
	m.SetComposeIncludeQuote(false)
	if mail.ComposeHTMLHasBlock(m.composeBodyHTML.Peek(), mail.ComposeQuoteAttr) {
		t.Fatal("草稿中应能关闭附带原文并移除引用块")
	}

	m.SendComposedEmail(false)
	tt.Advance(150 * time.Millisecond)

	old := mail.Message{
		ID: "old-draft", AccountID: acct.ID, Provider: mail.ProviderDemo, Subject: "旧草稿",
		To: []string{"team@example.com"}, BodyText: "旧草稿正文\n\n──────────\n签名甲",
		BodyHTML:   `<div>旧草稿正文</div><div><hr><p>签名甲</p></div>`,
		FolderRole: mail.RoleDrafts, Date: time.Now(),
	}
	m.OpenDraftCompose(old)
	if m.composeSigEnabled.Peek() {
		t.Fatal("旧草稿没有标记，签名开关应默认关闭")
	}
	if countSub(m.composeBodyHTML.Peek(), "签名甲") != 1 {
		t.Fatalf("旧草稿不应重复添加签名，实际=%q", m.composeBodyHTML.Peek())
	}
	assertZeroSignalViolations(t, tt)
}

func TestComposeBodyEditorFillsRemainingSpace(t *testing.T) {
	m := NewMailModel(nil, true)
	tt := myui.NewTester(BuildAppView(m), 1440, 900)
	tt.Advance(200 * time.Millisecond)
	m.OpenCompose("", "主题", "正文内容")
	tt.Advance(200 * time.Millisecond)

	field, ok := tt.Find("请输入邮件正文")
	if !ok {
		if m.composeEditorCapable {
			t.Skip("富文本编辑器没有可访问的占位文字")
		}
		t.Fatal("找不到正文编辑框")
	}
	bottom := field.Y + field.H
	// 1440x900 窗口中，写信弹窗底部约在 835；编辑框底部应贴近弹窗底部，占满剩余空间。
	if bottom < 800 {
		t.Fatalf("正文编辑框应占满剩余空间，实际底部=%v，区域=%v", bottom, field)
	}
	if field.H < 450 {
		t.Fatalf("正文编辑框高度不足，实际=%v", field.H)
	}
	assertZeroSignalViolations(t, tt)
}

func TestRecipientDropdownKeyboardSelection(t *testing.T) {
	m := NewMailModel(nil, true)
	m.knownContacts.Set([]ContactEntry{
		{Name: "Alice Zhang", Email: "alice@example.com"},
		{Name: "Alice Wang", Email: "alice.wang@example.com"},
	})
	tt := myui.NewTester(BuildAppView(m), 1440, 900)
	tt.Advance(150 * time.Millisecond)
	m.OpenCompose("", "", "")
	tt.Advance(150 * time.Millisecond)

	subjectBefore, ok := tt.Find("主题")
	_ = subjectBefore
	_ = ok

	if err := tt.Focus("输入姓名、邮箱或 @联系人"); err != nil {
		if err := tt.Click("输入姓名、邮箱或 @联系人"); err != nil {
			t.Fatalf("无法聚焦收件人输入框: %v", err)
		}
	}
	tt.Type("alice")
	tt.Advance(100 * time.Millisecond)
	list := m.SuggestRecipientContacts(m.composeTo.Peek())
	if len(list) < 2 {
		t.Fatalf("应匹配到两个联系人，实际=%+v", list)
	}
	if !tt.HasText(list[0].Email) || !tt.HasText(list[1].Email) {
		t.Fatal("下拉列表应显示候选联系人")
	}
	tt.Key(0, myui.KeyDown)
	tt.Key(0, myui.KeyEnter)
	tt.Advance(100 * time.Millisecond)
	if !strings.HasPrefix(m.composeTo.Peek(), list[1].Email) {
		t.Fatalf("按 ↓ 后按 Enter 应填入第二个候选，实际=%q，候选=%+v", m.composeTo.Peek(), list)
	}
	if !m.composeOpen.Peek() {
		t.Fatal("选择候选后写信窗口应保持打开")
	}

	m.composeCc.Set("")
	if err := tt.Click("输入抄送人邮箱"); err != nil {
		t.Fatalf("无法聚焦抄送输入框: %v", err)
	}
	tt.Type("alice")
	tt.Advance(100 * time.Millisecond)
	tt.Key(0, myui.KeyEscape)
	tt.Advance(100 * time.Millisecond)
	if !m.composeOpen.Peek() {
		t.Fatal("Esc 只应关闭下拉列表，写信窗口应保持打开")
	}
	if m.composeCc.Peek() != "alice" {
		t.Fatalf("Esc 不应填入候选，实际=%q", m.composeCc.Peek())
	}
	tt.Type(".w")
	tt.Advance(100 * time.Millisecond)
	tt.Key(0, myui.KeyTab)
	tt.Advance(100 * time.Millisecond)
	if !strings.Contains(m.composeCc.Peek(), "alice.wang@example.com") {
		t.Fatalf("Tab 应填入高亮候选，实际=%q", m.composeCc.Peek())
	}
	assertZeroSignalViolations(t, tt)
}

var _ = store.SignatureFormatHTML
