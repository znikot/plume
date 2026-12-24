package ui

import (
	"testing"
	"time"

	myui "github.com/egoist/mygo/ui"

	"github.com/KevinXC5/plume/internal/mail"
)

func TestAccountSegLabelFallback(t *testing.T) {
	if got := accountSegLabel(mail.AccountConfig{Label: " 公司邮箱 ", DisplayName: "Work", Email: "a@example.com"}); got != "公司邮箱" {
		t.Fatalf("优先使用邮箱名称，实际 %q", got)
	}
	if got := accountSegLabel(mail.AccountConfig{DisplayName: " Outlook ", Email: "a@example.com"}); got != "Outlook" {
		t.Fatalf("无名称时回退显示名，实际 %q", got)
	}
	if got := accountSegLabel(mail.AccountConfig{Email: "a@example.com"}); got != "a@example.com" {
		t.Fatalf("无名称与显示名时回退邮箱地址，实际 %q", got)
	}
}

func TestListAccountTabsShowFullNamesIconsAndScroll(t *testing.T) {
	m := NewMailModel(nil, true)
	m.accounts.Set([]mail.AccountConfig{
		{ID: "acct-corp", Provider: mail.ProviderOutlook, Email: "corp@example.com", Label: "公司邮箱"},
		{ID: "acct-outlook-work", Provider: mail.ProviderOutlook, Email: "work@outlook.example", Label: "Outlook 工作邮箱"},
		{ID: "acct-gmail", Provider: mail.ProviderGmail, Email: "me@gmail.example", Label: "Gmail 个人邮箱"},
		{ID: "acct-126", Provider: mail.ProviderIMAP, IconPreset: "126", Email: "me@126.example", Label: "网易126"},
		{ID: "acct-outlook-home", Provider: mail.ProviderOutlook, Email: "home@outlook.example", Label: "Outlook 家庭邮箱"},
		{ID: "acct-qq", Provider: mail.ProviderQQ, Email: "me@qq.example", Label: "QQ 邮箱"},
		{ID: "acct-icloud", Provider: mail.ProviderICloud, Email: "me@icloud.example", Label: "iCloud 邮箱"},
	})

	tt := myui.NewTester(BuildAppView(m), 1280, 820)
	tt.Advance(400 * time.Millisecond)
	assertZeroSignalViolations(t, tt)

	for _, label := range []string{
		"筛选账号：全部",
		"筛选账号：公司邮箱",
		"筛选账号：Outlook 工作邮箱",
		"筛选账号：Gmail 个人邮箱",
		"筛选账号：网易126",
		"筛选账号：Outlook 家庭邮箱",
		"筛选账号：QQ 邮箱",
		"筛选账号：iCloud 邮箱",
	} {
		if _, ok := tt.Find(label); !ok {
			t.Fatalf("切换条应完整展示 %s", label)
		}
	}

	shortTab, ok := tt.Find("筛选账号：公司邮箱")
	if !ok {
		t.Fatal("未找到公司邮箱标签")
	}
	longTab, ok := tt.Find("筛选账号：Outlook 工作邮箱")
	if !ok {
		t.Fatal("未找到 Outlook 工作邮箱标签")
	}
	if longTab.W <= shortTab.W {
		t.Fatalf("更长邮箱名应占用更宽标签：公司邮箱 %.1f，Outlook 工作邮箱 %.1f", shortTab.W, longTab.W)
	}

	if err := tt.Click("筛选账号：Outlook 工作邮箱"); err != nil {
		t.Fatalf("点击完整名称标签失败: %v", err)
	}
	tt.Advance(600 * time.Millisecond)
	if m.activeAccountID.Peek() != "acct-outlook-work" {
		t.Fatalf("点击标签后应切换到对应邮箱，实际 %s", m.activeAccountID.Peek())
	}
	stripAfterClick, ok := tt.Find("邮箱切换条")
	if !ok {
		t.Fatal("未找到邮箱切换条")
	}
	selectedTab, ok := tt.Find("筛选账号：Outlook 工作邮箱")
	if !ok {
		t.Fatal("选中后仍应找到 Outlook 工作邮箱标签")
	}
	if selectedTab.X < stripAfterClick.X-0.5 || selectedTab.X+selectedTab.W > stripAfterClick.X+stripAfterClick.W+0.5 {
		t.Fatalf("选中标签应完整滚入可视区域：tab=%+v strip=%+v", selectedTab, stripAfterClick)
	}

	if _, ok := tt.Find("向右滚动邮箱"); !ok {
		t.Fatal("标签超出列表宽度时应显示向右滚动按钮")
	}
	lastBefore, ok := tt.Find("筛选账号：iCloud 邮箱")
	if !ok {
		t.Fatal("未找到末尾邮箱标签")
	}

	if err := tt.Click("向右滚动邮箱"); err != nil {
		t.Fatalf("点击向右滚动失败: %v", err)
	}
	tt.Advance(250 * time.Millisecond)
	lastAfterClick, ok := tt.Find("筛选账号：iCloud 邮箱")
	if !ok {
		t.Fatal("滚动后仍应能找到末尾邮箱标签")
	}
	if lastAfterClick.X >= lastBefore.X {
		t.Fatalf("向右滚动后末尾标签应左移：滚动前 X=%.1f，滚动后 X=%.1f", lastBefore.X, lastAfterClick.X)
	}

	strip, ok := tt.Find("邮箱切换条")
	if !ok {
		t.Fatal("未找到邮箱切换条")
	}
	beforeWheel, _ := tt.Find("筛选账号：公司邮箱")
	tt.Scroll(myui.Point{X: strip.X + strip.W/2, Y: strip.Y + strip.H/2}, 48, 0)
	tt.Advance(200 * time.Millisecond)
	afterWheel, ok := tt.Find("筛选账号：公司邮箱")
	if !ok {
		t.Fatal("横向滚动后仍应能找到公司邮箱标签")
	}
	if afterWheel.X >= beforeWheel.X {
		t.Fatalf("横向滚动后标签应左移：滚动前 X=%.1f，滚动后 X=%.1f", beforeWheel.X, afterWheel.X)
	}

	beforeVert, _ := tt.Find("筛选账号：公司邮箱")
	tt.Scroll(myui.Point{X: strip.X + strip.W/2, Y: strip.Y + strip.H/2}, 0, 36)
	tt.Advance(200 * time.Millisecond)
	afterVert, ok := tt.Find("筛选账号：公司邮箱")
	if !ok {
		t.Fatal("竖向滚轮映射后仍应能找到公司邮箱标签")
	}
	if afterVert.X >= beforeVert.X {
		t.Fatalf("竖向滚轮应映射为向右滚动：滚动前 X=%.1f，滚动后 X=%.1f", beforeVert.X, afterVert.X)
	}
	assertZeroSignalViolations(t, tt)
}

func TestListAccountTabsFitWithoutScrollButtons(t *testing.T) {
	m := NewMailModel(nil, true)
	tt := myui.NewTester(BuildAppView(m), 1440, 900)
	tt.Advance(400 * time.Millisecond)
	if _, ok := tt.Find("筛选账号：工作"); !ok {
		t.Fatal("演示账号应显示完整名称「工作」")
	}
	if _, ok := tt.Find("向右滚动邮箱"); ok {
		t.Fatal("演示账号标签未超出宽度时不应显示滚动按钮")
	}
	assertZeroSignalViolations(t, tt)
}
