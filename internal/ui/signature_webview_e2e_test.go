//go:build e2e

package ui

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image/color"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	myui "github.com/egoist/mygo/ui"

	"github.com/KevinXC5/plume/internal/mail"
	"github.com/KevinXC5/plume/internal/store"
)

// TestRealWKWebViewSignatureAndIntegratedComposeE2E 在真实系统 WebView 中验证：
// 1. 设置页签名可视化编辑器显示签名图片、支持插入图片和格式命令，快照可读取；
// 2. 写信正文编辑器在同一个编辑区显示正文、签名和引用原文，签名图片和原文图片正常加载；
// 3. 通过编辑器脚本移除和重新插入签名块、引用块，顺序保持为正文、签名、引用原文；
// 4. 深色主题切换后内容保留。
func TestRealWKWebViewSignatureAndIntegratedComposeE2E(t *testing.T) {
	if os.Getenv("PLUME_WEBVIEW_E2E") == "" {
		t.Skip("设置 PLUME_WEBVIEW_E2E=1 并在 -tags e2e 下运行真实 WebView 端到端测试")
	}
	tmpDir := t.TempDir()
	st, err := store.New(tmpDir)
	if err != nil {
		t.Fatal(err)
	}
	eng, err := mail.NewEngine(st)
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	png := makeE2EPNG(64, 24, color.RGBA{79, 70, 229, 255}, color.RGBA{14, 165, 233, 255})
	hash, err := st.SaveSignatureImage(png)
	if err != nil {
		t.Fatal(err)
	}
	if perr := mygo.Protocol.Handle(mailWebViewScheme, newInlineImageHandler(eng)); perr != nil && !strings.Contains(perr.Error(), "already") {
		t.Logf("注册自定义协议: %v", perr)
	}

	model := NewMailModel(eng, true)
	var (
		win     *mygo.Window
		sigMgr  *managedSignatureEditorWebView
		editMgr *managedComposeEditorWebView
	)
	ready := make(chan struct{})
	mygo.RunOnMain(func() {
		win = mygo.NewWindow(mygo.WindowOptions{
			Title:  "Plume Signature E2E",
			Width:  1000,
			Height: 760,
			Content: myui.View(func() {
				myui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
					myui.Box().Style(s.Width(s.Fill), s.Height(s.Px(260))).Children(func() {
						myui.DynamicOn(model.signatureEditorView.Get, func(wv *mygo.WebView) {
							if wv != nil {
								myui.WebView(wv).Style(s.Width(s.Fill), s.Height(s.Fill))
							}
						})
					})
					myui.Box().Style(s.Width(s.Fill), s.Grow(1)).Children(func() {
						myui.DynamicOn(model.composeEditorView.Get, func(wv *mygo.WebView) {
							if wv != nil {
								myui.WebView(wv).Style(s.Width(s.Fill), s.Height(s.Fill))
							}
						})
					})
				})
			}),
		})
		model.win = win
		sigMgr = &managedSignatureEditorWebView{win: win, model: model, viewSig: model.signatureEditorView}
		registerSignatureEditorBridge(sigMgr)
		editMgr = newManagedComposeEditorWebView(win, model, model.composeEditorView, model.composeEditorHeight)
		registerComposeEditorBridge(editMgr)
		win.Show()
		close(ready)
	})
	<-ready
	defer mygo.RunOnMain(func() {
		sigMgr.Release()
		editMgr.ScheduleRelease(0)
		if win != nil && !win.IsDestroyed() {
			win.Destroy()
		}
	})

	sigHTML := `<p><b>Alex Chen</b></p><p><img src="plume-img://` + hash + `" alt="签名图片"></p>`
	sigMgr.Open(sigHTML, false, false)
	waitUntil(t, "签名编辑器就绪并显示图片", 8*time.Second, func() bool {
		wv := model.signatureEditorView.Peek()
		if wv == nil || wv.IsDestroyed() {
			return false
		}
		return evalString(t, wv.Page(), `(() => {
			const img = document.querySelector('#editor img');
			return (window.__plumeEditor && img && img.complete && img.naturalWidth > 0 && document.querySelector('#editor b')) ? 'ok' : '';
		})()`) == "ok"
	})
	sigPage := model.signatureEditorView.Peek().Page()
	if got := evalString(t, sigPage, `typeof window.__plumeEditor.insertImage`); got != "function" {
		t.Fatalf("签名编辑器应提供插入图片接口，实际=%q", got)
	}
	dataURL := "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)
	evalString(t, sigPage, fmt.Sprintf(`window.__plumeEditor.insertImage(%q); 'ok'`, dataURL))
	evalString(t, sigPage, `window.__plumeEditor.exec('underline'); 'ok'`)
	waitUntil(t, "签名编辑器插入图片", 4*time.Second, func() bool {
		return evalString(t, sigPage, `String(document.querySelectorAll('#editor img').length)`) == "2"
	})
	snap := evalString(t, sigPage, `JSON.stringify(window.__plumeEditor.snapshot())`)
	if !strings.Contains(snap, "/inline-img/"+hash) || !strings.Contains(snap, "Alex Chen") {
		t.Fatalf("签名编辑器快照应包含签名文字和图片，实际=%s", snap)
	}
	if overflow := evalString(t, sigPage, `getComputedStyle(document.body).overflowY`); overflow != "auto" {
		t.Fatalf("签名编辑器内容超出时应在内部滚动，overflow=%q", overflow)
	}
	sigMgr.SetTheme(true, false)
	waitUntil(t, "签名编辑器切换深色", 4*time.Second, func() bool {
		return evalString(t, sigPage, `document.documentElement.classList.contains('dark') && document.querySelector('#editor b') ? 'ok' : ''`) == "ok"
	})
	t.Log("[PASS] 签名可视化编辑器显示图片、插入图片并切换深色主题")

	quote := mail.BuildComposeQuoteBlock("在昨天，产品团队写道：", "",
		`<html><head><style>td.cell{border:3px solid rgb(255, 0, 0)}</style></head><body><table><tr><td class="cell">593.61</td></tr></table><p><img id="quote-img" src="`+dataURL+`"></p></body></html>`, "", false)
	content := "<div>收到，已核对。</div>" + mail.BuildComposeSignatureBlock(mail.SignatureImagesToEditorSrc(sigHTML)) + mail.SignatureImagesToEditorSrc(quote)
	editMgr.Open(content, "", false, false)
	waitUntil(t, "一体化写信编辑器加载签名和引用", 8*time.Second, func() bool {
		wv := model.composeEditorView.Peek()
		if wv == nil || wv.IsDestroyed() {
			return false
		}
		return evalString(t, wv.Page(), `(() => {
			const ed = document.getElementById('editor');
			if (!window.__plumeEditor || !ed) return '';
			const sig = ed.querySelector('[data-plume-signature]');
			const quote = ed.querySelector('[data-plume-quote]');
			const imgs = Array.from(ed.querySelectorAll('img'));
			const loaded = imgs.length >= 2 && imgs.every(i => i.complete && i.naturalWidth > 0);
			return (sig && quote && loaded && quote.querySelector('table')) ? 'ok' : '';
		})()`) == "ok"
	})
	page := model.composeEditorView.Peek().Page()
	order := evalString(t, page, `(() => {
		const html = document.getElementById('editor').innerHTML;
		const body = html.indexOf('收到'), sig = html.indexOf('data-plume-signature'), quote = html.indexOf('data-plume-quote');
		return (body >= 0 && body < sig && sig < quote) ? 'ok' : [body, sig, quote].join(',');
	})()`)
	if order != "ok" {
		t.Fatalf("编辑器内容顺序应为正文、签名、引用原文，实际位置=%s", order)
	}
	if border := evalString(t, page, `getComputedStyle(document.querySelector('[data-plume-quote] td.cell')).borderTopWidth + '|' + getComputedStyle(document.querySelector('[data-plume-quote] td.cell')).borderTopColor`); border != "3px|rgb(255, 0, 0)" {
		t.Fatalf("引用原文的 <style> 应在引用块内生效，实际=%q", border)
	}
	if bodyBorder := evalString(t, page, `getComputedStyle(document.getElementById('editor')).color`); strings.Contains(bodyBorder, "255, 0, 0") {
		t.Fatalf("引用原文样式不应影响正文，实际=%q", bodyBorder)
	}

	evalString(t, page, `window.__plumeEditor.setSignature(''); 'ok'`)
	if got := evalString(t, page, `String(!!document.querySelector('#editor [data-plume-signature]')) + ',' + String(!!document.querySelector('#editor [data-plume-quote]'))`); got != "false,true" {
		t.Fatalf("移除签名块后引用块应保留，实际=%q", got)
	}
	sigBlock, _ := jsonString(mail.BuildComposeSignatureBlock("<b>Alex Chen</b>"))
	evalString(t, page, `window.__plumeEditor.setSignature(`+sigBlock+`); 'ok'`)
	if got := evalString(t, page, `(() => { const h = document.getElementById('editor').innerHTML; return String(h.indexOf('data-plume-signature') < h.indexOf('data-plume-quote') && document.querySelectorAll('#editor [data-plume-signature]').length === 1); })()`); got != "true" {
		t.Fatal("重新插入的签名块应位于引用块之前且只有一个")
	}
	evalString(t, page, `window.__plumeEditor.setQuote(''); 'ok'`)
	if got := evalString(t, page, `String(!!document.querySelector('#editor [data-plume-quote]'))`); got != "false" {
		t.Fatal("应能移除引用块")
	}
	quoteBlock, _ := jsonString(mail.SignatureImagesToEditorSrc(quote))
	evalString(t, page, `window.__plumeEditor.setQuote(`+quoteBlock+`); 'ok'`)

	snap = evalString(t, page, `JSON.stringify(window.__plumeEditor.snapshot())`)
	if !strings.Contains(snap, `"hasSignature":true`) || !strings.Contains(snap, `"hasQuote":true`) || !strings.Contains(snap, "data-plume-signature") {
		t.Fatalf("编辑器快照应保留签名和引用标记，实际=%s", snap)
	}
	evalString(t, page, `(() => {
		const sig = document.querySelector('#editor [data-plume-signature]');
		sig.insertAdjacentHTML('beforeend', '<img id="cid-img" src="cid:07504A1FA9994D5F9ADF"><img id="sig-img" src="data:image/png;base64,`+base64.StdEncoding.EncodeToString(png)+`">');
		return 'ok';
	})()`)
	if got := evalString(t, page, `getComputedStyle(document.getElementById('cid-img')).display`); got != "none" {
		t.Fatalf("无法加载的 cid 图片不应显示裂图，display=%q", got)
	}
	if got := evalString(t, page, `(() => { const s = getComputedStyle(document.getElementById('sig-img')); return s.borderTopLeftRadius + '|' + s.marginTop; })()`); got != "0px|0px" {
		t.Fatalf("签名图片应保留原始外观，不加圆角和外边距，实际=%q", got)
	}
	if got := evalString(t, page, `getComputedStyle(document.body).overflowY + '|' + (document.documentElement.clientHeight > 0)`); got != "auto|true" {
		t.Fatalf("正文编辑框内容超出时应在内部滚动，实际=%q", got)
	}
	if got := evalString(t, page, `String(document.getElementById('editor').getBoundingClientRect().height >= window.innerHeight - 1)`); got != "true" {
		t.Fatal("正文编辑区域应铺满编辑框高度")
	}

	reserved := composeBodyReservedLines + mail.BuildComposeSignatureBlock("<p><b>Alex Chen</b></p>") + mail.SignatureImagesToEditorSrc(quote)
	reservedJSON, _ := jsonString(reserved)
	evalString(t, page, `document.getElementById('editor').innerHTML = `+reservedJSON+`; 'ok'`)
	placeholder := evalString(t, page, `(() => {
		const ed = document.getElementById('editor');
		const before = getComputedStyle(ed, '::before');
		const blanks = Array.from(ed.children).filter(n => n.tagName === 'DIV' && n.innerHTML === '<br>' && !n.attributes.length).length;
		return ed.getAttribute('data-placeholder') + '|' + before.content + '|' + ed.classList.contains('plume-placeholder') + '|' + blanks;
	})()`)
	if placeholder != `请输入邮件正文|"请输入邮件正文"|true|3` {
		t.Fatalf("空白正文预留两行并在签名前显示占位文字“请输入邮件正文”，实际=%q", placeholder)
	}
	evalString(t, page, `(() => { const ed = document.getElementById('editor'); ed.firstChild.innerHTML = '正文内容'; ed.dispatchEvent(new Event('input', {bubbles:true})); return 'ok'; })()`)
	if got := evalString(t, page, `String(document.getElementById('editor').classList.contains('plume-placeholder')) + '|' + getComputedStyle(document.getElementById('editor'), '::before').content`); got != "false|none" {
		t.Fatalf("输入正文后占位文字应隐藏，实际=%q", got)
	}
	evalString(t, page, `(() => { const ed = document.getElementById('editor'); ed.innerHTML = '<br>'; ed.dispatchEvent(new Event('input', {bubbles:true})); return 'ok'; })()`)
	if got := evalString(t, page, `getComputedStyle(document.getElementById('editor'), '::before').content`); got != `"请输入邮件正文"` {
		t.Fatalf("清空正文后占位文字应重新显示，实际=%q", got)
	}
	evalString(t, page, `document.getElementById('editor').innerHTML = `+reservedJSON+`; 'ok'`)
	t.Log("[PASS] 空白正文预留两行，并显示占位文字“请输入邮件正文”")

	editMgr.SetTheme(true, false)
	waitUntil(t, "写信编辑器切换深色", 4*time.Second, func() bool {
		return evalString(t, page, `document.documentElement.classList.contains('dark') && document.querySelector('#editor [data-plume-quote] table') ? 'ok' : ''`) == "ok"
	})
	t.Log("[PASS] 一体化写信编辑器包含签名和引用原文，图片加载正常，块可插入和移除")
}

func jsonString(v string) (string, error) {
	b, err := json.Marshal(v)
	return string(b), err
}
