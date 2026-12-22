//go:build e2e

package ui

import (
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	myui "github.com/egoist/mygo/ui"

	"github.com/KevinXC5/plume/internal/mail"
)

func TestRealWKWebViewReaderQuoteFoldingE2E(t *testing.T) {
	if os.Getenv("PLUME_WEBVIEW_E2E") == "" {
		t.Skip("设置 PLUME_WEBVIEW_E2E=1 并在 -tags e2e 下运行真实 WebView 端到端测试")
	}

	var (
		win *mygo.Window
		wv  *mygo.WebView
	)
	ready := make(chan struct{})
	mygo.RunOnMain(func() {
		win = mygo.NewWindow(mygo.WindowOptions{
			Title:  "Plume quote folding E2E",
			Width:  900,
			Height: 640,
			Content: myui.View(func() {
				myui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
					if wv != nil {
						myui.WebView(wv).Style(s.Width(s.Fill), s.Height(s.Fill))
					}
				})
			}),
		})
		var err error
		wv, err = win.NewWebView(mygo.WebViewOptions{
			Page: mygo.PageOptions{
				Session:   mygo.NewEphemeralSession(),
				Untrusted: true,
			},
		})
		if err != nil {
			panic(err)
		}
		win.Show()
		close(ready)
	})
	<-ready
	defer mygo.RunOnMain(func() {
		if wv != nil && !wv.IsDestroyed() {
			wv.Destroy()
		}
		if win != nil && !win.IsDestroyed() {
			win.Destroy()
		}
	})

	cases := []struct {
		name string
		html string
	}{
		{"reply-cite", `<p>收到，谢谢。</p><div>在 2026年12月5日，同事写道：</div><blockquote type="cite"><div>请确认下周排期。</div></blockquote>`},
		{"qq-original", `<div>请查收</div><div id="original-content"><div>------------------ 原始邮件 ------------------</div><div><b>发件人:</b> a@example.com</div><div>原文</div></div>`},
		{"foxmail", `<div>你好</div><div class="foxmail_blockquote_fromhere_element"><div>------------------ 原始邮件 ------------------</div></div><br><div class="mail_quote_ABC"><div><b>发件人</b>: a@example.com</div><div>原文</div></div>`},
		{"outlook", `<div>回复内容</div><hr><div id="divRplyFwdMsg"><b>发件人:</b> a@example.com<br><b>发送时间:</b> Monday</div><div>原文内容</div>`},
		{"plume-forward", mail.BuildComposedEmailHTML("转发说明", "", "转发的邮件", "发件人：a@example.com", "<p>原转发正文</p>", "", true)},
		{"gmail", `<div>好的</div><div class="gmail_quote"><div class="gmail_attr">On Mon, A wrote:<br></div><blockquote class="gmail_quote">original</blockquote></div>`},
	}

	type result struct {
		Buttons       int    `json:"buttons"`
		Initial       string `json:"initial"`
		InitialText   string `json:"initialText"`
		Expanded      string `json:"expanded"`
		ExpandedText  string `json:"expandedText"`
		Collapsed     string `json:"collapsed"`
		CollapsedText string `json:"collapsedText"`
	}

	for i, tc := range cases {
		doc := mail.WrapEmailHTMLWithOptions(tc.html, i%2 == 1, uint64(100+i), false)
		mygo.RunOnMain(func() {
			wv.Page().LoadHTML(doc, mailWebViewBaseURL)
		})
		var got result
		waitUntil(t, tc.name+" 引用折叠按钮", 6*time.Second, func() bool {
			raw := evalString(t, wv.Page(), `(() => {
				const buttons = document.querySelectorAll('#plume-mail-root .plume-quote-toggle');
				const block = document.querySelector('#plume-mail-root .plume-quote-wrap > .plume-quote-block');
				if (!buttons.length || !block) return JSON.stringify({buttons: buttons.length});
				const btn = buttons[0];
				const out = {
					buttons: buttons.length,
					initial: getComputedStyle(block).display,
					initialText: btn.textContent
				};
				btn.click();
				out.expanded = getComputedStyle(block).display;
				out.expandedText = btn.textContent;
				btn.click();
				out.collapsed = getComputedStyle(block).display;
				out.collapsedText = btn.textContent;
				return JSON.stringify(out);
			})()`)
			if err := json.Unmarshal([]byte(raw), &got); err != nil {
				return false
			}
			return got.Buttons > 0 && got.Collapsed != ""
		})
		if got.Buttons != 1 {
			t.Errorf("%s: 期望 1 个引用折叠按钮，实际 %d", tc.name, got.Buttons)
		}
		if got.Initial != "none" || got.InitialText != "展开引用内容" {
			t.Errorf("%s: 引用默认应折叠，display=%q text=%q", tc.name, got.Initial, got.InitialText)
		}
		if got.Expanded == "none" || got.ExpandedText != "收起引用内容" {
			t.Errorf("%s: 点击后应展开引用，display=%q text=%q", tc.name, got.Expanded, got.ExpandedText)
		}
		if got.Collapsed != "none" || got.CollapsedText != "展开引用内容" {
			t.Errorf("%s: 再次点击应重新折叠，display=%q text=%q", tc.name, got.Collapsed, got.CollapsedText)
		}
	}
}
