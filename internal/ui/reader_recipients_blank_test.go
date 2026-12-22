package ui

import (
	"testing"
	"time"

	myui "github.com/egoist/mygo/ui"

	"github.com/KevinXC5/plume/internal/mail"
)

func TestReaderRecipientsExpandedBlankSpaceBesideChips(t *testing.T) {
	m := NewMailModel(nil, true)
	msg := mail.Message{
		ID:        "demo:recipients-blank",
		AccountID: "demo-work",
		FromName:  "Alice",
		FromEmail: "alice@example.org",
		To:        []string{"Bob <bob@example.org>", "Carol <carol@example.org>"},
		Cc:        []string{"Dave <dave@example.org>", "Erin <erin@example.org>"},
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

	if err := tt.Click("Bob、Carol"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(200 * time.Millisecond)
	if !m.readerToRecipientsExpanded.Peek() {
		t.Fatal("收件人未展开")
	}
	bob, ok := tt.Find("Bob")
	if !ok {
		t.Fatal("未找到 Bob")
	}
	carol, ok := tt.Find("Carol")
	if !ok {
		t.Fatal("未找到 Carol")
	}
	right := carol.X + carol.W + 180
	tt.ClickAt(myui.Point{X: right, Y: carol.Y + carol.H/2})
	tt.Advance(200 * time.Millisecond)
	t.Logf("bob=%+v carol=%+v clickX=%.1f expanded_after_right_blank=%v", bob, carol, right, m.readerToRecipientsExpanded.Peek())
	if m.readerToRecipientsExpanded.Peek() {
		t.Fatal("点击展开后收件人行右侧空白处应收起")
	}

	if err := tt.Click("Dave、Erin"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(200 * time.Millisecond)
	if !m.readerCcRecipientsExpanded.Peek() {
		t.Fatal("抄送未展开")
	}
	erin, ok := tt.Find("Erin")
	if !ok {
		t.Fatal("未找到 Erin")
	}
	tt.ClickAt(myui.Point{X: erin.X + erin.W + 180, Y: erin.Y + erin.H/2})
	tt.Advance(200 * time.Millisecond)
	if m.readerCcRecipientsExpanded.Peek() {
		t.Fatal("点击展开后抄送行右侧空白处应收起")
	}

	if err := tt.Click("Bob、Carol"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(200 * time.Millisecond)
	bobEmail, ok := tt.Find("<bob@example.org>")
	if !ok {
		t.Fatal("未找到 Bob 的邮箱")
	}
	carol, ok = tt.Find("Carol")
	if !ok {
		t.Fatal("未找到 Carol")
	}
	// 标签带有左右内边距，空隙位于 Bob 标签右边缘与 Carol 标签左边缘之间。
	gapX := (bobEmail.X + bobEmail.W + 7 + carol.X - 7) / 2
	tt.ClickAt(myui.Point{X: gapX, Y: carol.Y + carol.H/2})
	tt.Advance(200 * time.Millisecond)
	t.Logf("gapX=%.1f expanded_after_gap=%v", gapX, m.readerToRecipientsExpanded.Peek())
	if m.readerToRecipientsExpanded.Peek() {
		t.Fatal("点击展开后联系人标签之间的空白处应收起")
	}

	if !m.readerToRecipientsExpanded.Peek() {
		if err := tt.Click("Bob、Carol"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(200 * time.Millisecond)
	}
	if err := tt.Click("Bob"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(200 * time.Millisecond)
	if !m.readerToRecipientsExpanded.Peek() {
		t.Fatal("点击联系人标签不应收起收件人列表")
	}
}
