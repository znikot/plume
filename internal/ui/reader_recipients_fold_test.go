package ui

import (
	"testing"
	"time"

	myui "github.com/egoist/mygo/ui"

	"github.com/KevinXC5/plume/internal/mail"
)

func TestReaderRecipientsRowCollapseOnBlankClick(t *testing.T) {
	m := NewMailModel(nil, true)
	msg := mail.Message{
		ID:        "demo:recipients-fold",
		AccountID: "demo-work",
		FromName:  "Alice",
		FromEmail: "alice@example.org",
		To:        []string{"Bob <bob@example.org>", "Carol <carol@example.org>"},
		Subject:   "折叠测试",
		BodyText:  "正文",
		Date:      time.Now(),
	}
	m.messages.Set([]mail.Message{msg})
	m.filteredMessages.Set([]mail.Message{msg})
	m.selectedID.Set(msg.ID)
	m.selectedMessage.Set(&msg)

	tt := myui.NewTester(BuildAppView(m), 1280, 800)
	tt.Advance(300 * time.Millisecond)
	assertZeroSignalViolations(t, tt)

	if err := tt.Click("Bob、Carol"); err != nil {
		t.Fatalf("点击摘要: %v", err)
	}
	tt.Advance(200 * time.Millisecond)
	if !m.readerToRecipientsExpanded.Peek() {
		t.Fatal("点击摘要后收件人应收起展开")
	}

	if err := tt.Click("收件人"); err != nil {
		t.Fatalf("点击收件人标签: %v", err)
	}
	tt.Advance(200 * time.Millisecond)
	if m.readerToRecipientsExpanded.Peek() {
		t.Fatal("再次点击收件人行空白（标签）后应收起")
	}
}