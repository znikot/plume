package ui

import (
	"image/png"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/KevinXC5/plume/internal/mail"
	myui "github.com/egoist/mygo/ui"
)

func TestRecipientChipsSemicolonDeleteAndBackspace(t *testing.T) {
	m := NewMailModel(nil, true)
	m.knownContacts.Set([]ContactEntry{
		{Name: "Alice Zhang", Email: "alice@example.com"},
		{Name: "Bob Chen", Email: "bob@example.com"},
	})
	tt := myui.NewTester(BuildAppView(m), 1440, 900)
	tt.Advance(150 * time.Millisecond)
	m.OpenCompose("", "", "")
	tt.Advance(150 * time.Millisecond)

	if err := tt.Focus("输入姓名、邮箱或 @联系人"); err != nil {
		t.Fatal(err)
	}
	tt.Type("alice@example.com;")
	tt.Advance(100 * time.Millisecond)
	if !tt.HasText("删除 Alice Zhang") {
		t.Fatal("输入分号后，收件人应显示为带删除按钮的 chip")
	}
	if !strings.Contains(m.composeTo.Peek(), "alice@example.com") {
		t.Fatalf("chip 对应的地址应保留在收件人中，实际=%q", m.composeTo.Peek())
	}

	tt.Type("bob@example.com;")
	tt.Advance(100 * time.Millisecond)
	if !tt.HasText("删除 Bob Chen") {
		t.Fatal("第二个收件人应显示为 chip")
	}

	tt.Key(0, myui.KeyBackspace)
	tt.Advance(100 * time.Millisecond)
	if tt.HasText("删除 Bob Chen") || strings.Contains(m.composeTo.Peek(), "bob@example.com") {
		t.Fatalf("输入框为空时按 Backspace 应删除最后一个 chip，实际=%q", m.composeTo.Peek())
	}
	if !tt.HasText("删除 Alice Zhang") {
		t.Fatal("Backspace 只应删除最后一个 chip")
	}

	if err := tt.Click("删除 Alice Zhang"); err != nil {
		t.Fatalf("无法点击 chip 删除按钮: %v", err)
	}
	tt.Advance(100 * time.Millisecond)
	if tt.HasText("删除 Alice Zhang") || strings.Contains(m.composeTo.Peek(), "alice@example.com") {
		t.Fatalf("点击删除按钮应移除 chip，实际=%q", m.composeTo.Peek())
	}

	if err := tt.Focus("输入抄送人邮箱"); err != nil {
		t.Fatal(err)
	}
	tt.Type("bob")
	tt.Advance(100 * time.Millisecond)
	tt.Key(0, myui.KeyEnter)
	tt.Advance(100 * time.Millisecond)
	if !tt.HasText("删除 Bob Chen") || !strings.Contains(m.composeCc.Peek(), "bob@example.com") {
		t.Fatalf("从下拉列表选定的抄送人应显示为 chip，实际=%q", m.composeCc.Peek())
	}

	if os.Getenv("PLUME_CHIP_SHOT") != "" {
		f, _ := os.Create("/tmp/plume-recipient-chips.png")
		_ = png.Encode(f, tt.Image())
		f.Close()
	}
	assertZeroSignalViolations(t, tt)
}

func TestReplyRecipientsShownAsChips(t *testing.T) {
	m := NewMailModel(nil, true)
	tt := myui.NewTester(BuildAppView(m), 1440, 900)
	tt.Advance(150 * time.Millisecond)
	m.OpenCompose("team@example.com, other@example.com", "", "")
	tt.Advance(150 * time.Millisecond)
	if !tt.HasText("删除 team@example.com") || !tt.HasText("删除 other@example.com") {
		t.Fatal("已有的收件人应显示为 chip")
	}
	if got := splitRecipients(m.composeTo.Peek()); len(got) != 2 {
		t.Fatalf("收件人应保持两个地址，实际=%q", m.composeTo.Peek())
	}
}

func TestDuplicateRecipientChipsAndSuggestionAfterChip(t *testing.T) {
	m := NewMailModel(nil, true)
	m.knownContacts.Set([]ContactEntry{
		{Name: "Alice Zhang", Email: "alice@example.com"},
		{Name: "Bob Chen", Email: "bob@example.com"},
	})
	tt := myui.NewTester(BuildAppView(m), 1440, 900)
	tt.Advance(150 * time.Millisecond)
	m.OpenCompose("alice@example.com; alice@example.com; ", "", "")
	tt.Advance(150 * time.Millisecond)

	count := 0
	for _, node := range tt.Access().Nodes {
		if node.Label == "删除 alice@example.com" || node.Label == "删除 Alice Zhang" {
			count++
		}
	}
	if count != 2 {
		t.Fatalf("重复的收件人应各自显示为 chip，实际删除按钮数量=%d", count)
	}
	if err := tt.Click("删除 Alice Zhang"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(100 * time.Millisecond)
	if got := splitRecipients(m.composeTo.Peek()); len(got) != 1 {
		t.Fatalf("删除其中一个重复 chip 后应剩一个地址，实际=%q", m.composeTo.Peek())
	}

	if err := tt.Focus("输入姓名、邮箱或 @联系人"); err != nil {
		t.Fatal(err)
	}
	tt.Type("bo")
	tt.Advance(100 * time.Millisecond)
	tt.Key(0, myui.KeyEnter)
	tt.Advance(100 * time.Millisecond)
	if !tt.HasText("删除 Bob Chen") || !strings.Contains(m.composeTo.Peek(), "bob@example.com") {
		t.Fatalf("已有 chip 之后仍应能从下拉列表选定联系人，实际=%q", m.composeTo.Peek())
	}

	m.OpenCompose("alice@example.com；", "", "")
	tt.Advance(100 * time.Millisecond)
	if err := tt.Focus("输入姓名、邮箱或 @联系人"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("删除 Alice Zhang") {
		t.Fatal("全角分号确定的收件人应显示为 chip")
	}
	assertZeroSignalViolations(t, tt)
}

func TestDraftWithEmptyBodyReservesTwoLines(t *testing.T) {
	sig := mail.BuildComposeSignatureBlock("<p>签名甲</p>")
	cases := []struct {
		name string
		html string
		want string
	}{
		{"空白草稿", "", composeBodyReservedLines},
		{"只有签名", sig, composeBodyReservedLines + sig},
		{"已有两行", composeBodyReservedLines + sig, composeBodyReservedLines + sig},
		{"已有正文", "<div>已有正文</div>" + sig, "<div>已有正文</div>" + sig},
		{"完整文档", "<!doctype html><html><head></head><body>" + sig + "</body></html>", "<!doctype html><html><head></head><body>" + composeBodyReservedLines + sig + "</body></html>"},
	}
	for _, tc := range cases {
		if got := ensureDraftBodyReservedLines(tc.html); got != tc.want {
			t.Errorf("%s: 得到 %q，期望 %q", tc.name, got, tc.want)
		}
	}
}

func TestComposeBodyReservesTwoLines(t *testing.T) {
	m := NewMailModel(nil, true)
	acct := m.accounts.Peek()[0]
	m.OpenSignatureSettings(acct.ID)
	m.signatureSourceMode.Set(true)
	m.signatureText.Set("<p>签名甲</p>")
	m.SaveSignature()
	m.settingsOpen.Set(false)

	m.activeAccountID.Set(acct.ID)
	m.OpenCompose("", "", "")
	html := m.composeBodyHTML.Peek()
	if !strings.HasPrefix(html, composeBodyReservedLines) {
		t.Fatalf("空白正文应预留两行，实际=%q", html)
	}
	if strings.Index(html, composeBodyReservedLines) > strings.Index(html, mail.ComposeSignatureAttr) {
		t.Fatal("预留的两行应位于签名之前")
	}

	m.OpenCompose("", "", "已有正文")
	if strings.HasPrefix(m.composeBodyHTML.Peek(), composeBodyReservedLines) {
		t.Fatalf("已有正文时不应额外插入空白行，实际=%q", m.composeBodyHTML.Peek())
	}
}
