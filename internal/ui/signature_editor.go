package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	myui "github.com/egoist/mygo/ui"

	"github.com/KevinXC5/plume/internal/mail"
)

type signatureEditorBridge struct {
	mu  sync.RWMutex
	mgr *managedSignatureEditorWebView
}

var (
	globalSignatureBridge     = &signatureEditorBridge{}
	globalSignatureBridgeOnce sync.Once
)

func registerSignatureEditorBridge(mgr *managedSignatureEditorWebView) {
	globalSignatureBridge.mu.Lock()
	globalSignatureBridge.mgr = mgr
	globalSignatureBridge.mu.Unlock()
	globalSignatureBridgeOnce.Do(func() {
		mygo.BindAs("plumeSignature", globalSignatureBridge)
	})
}

func (b *signatureEditorBridge) activeManagerFor(ctx context.Context) *managedSignatureEditorWebView {
	b.mu.RLock()
	mgr := b.mgr
	b.mu.RUnlock()
	if mgr == nil {
		return nil
	}
	caller := mygo.CallerPage(ctx)
	if caller == nil || !mgr.isActivePage(caller) {
		return nil
	}
	return mgr
}

// Sync 接收签名可视化编辑器推送的 HTML。
func (b *signatureEditorBridge) Sync(ctx context.Context, p composeEditorSyncPayload) {
	mgr := b.activeManagerFor(ctx)
	if mgr == nil || mgr.model == nil || mgr.sessionSeq.Load() != p.Session {
		return
	}
	htmlStr := signatureSourceFromEditor(p.HTML)
	mgr.model.dispatch(func() {
		if mgr.sessionSeq.Load() != p.Session || mgr.model.signatureSourceMode.Peek() {
			return
		}
		mgr.model.signatureText.Set(htmlStr)
	})
}

// Notify 显示签名编辑器中的提示。
func (b *signatureEditorBridge) Notify(ctx context.Context, msg string) {
	mgr := b.activeManagerFor(ctx)
	if mgr == nil || mgr.model == nil {
		return
	}
	txt := strings.TrimSpace(msg)
	if txt == "" {
		return
	}
	mgr.model.dispatch(func() {
		mgr.model.Notify(txt)
	})
}

// managedSignatureEditorWebView 管理设置页签名可视化编辑器。
type managedSignatureEditorWebView struct {
	win     *mygo.Window
	model   *MailModel
	viewSig *myui.Signal[*mygo.WebView]

	mu         sync.Mutex
	wv         *mygo.WebView
	activePage *mygo.Page
	sessionSeq atomic.Uint64
}

func (mw *managedSignatureEditorWebView) isActivePage(p *mygo.Page) bool {
	if mw == nil || p == nil {
		return false
	}
	mw.mu.Lock()
	ok := mw.activePage != nil && mw.activePage == p && mw.wv != nil && !mw.wv.IsDestroyed()
	mw.mu.Unlock()
	return ok
}

func (mw *managedSignatureEditorWebView) HasLiveWebView() bool {
	if mw == nil {
		return false
	}
	mw.mu.Lock()
	defer mw.mu.Unlock()
	return mw.wv != nil && !mw.wv.IsDestroyed()
}

func (mw *managedSignatureEditorWebView) Release() {
	if mw == nil {
		return
	}
	mw.sessionSeq.Add(1)
	mygo.RunOnMain(func() {
		mw.mu.Lock()
		old := mw.wv
		mw.wv = nil
		mw.activePage = nil
		mw.mu.Unlock()
		if mw.win != nil && !mw.win.IsDestroyed() {
			mw.win.Update(func() { mw.viewSig.Set(nil) })
		} else {
			mw.viewSig.Set(nil)
		}
		if old != nil && !old.IsDestroyed() {
			old.Destroy()
		}
	})
}

func buildSignatureEditorHTML(session uint64, initialHTML string, dark, smartisan bool) string {
	doc := buildComposeEditorHTML(session, initialHTML, "", dark, smartisan)
	doc = strings.ReplaceAll(doc, "plumeCompose.", "plumeSignature.")
	doc = strings.ReplaceAll(doc, "overflow: hidden;", "overflow: auto;")
	doc = strings.ReplaceAll(doc, `data-placeholder="请输入邮件正文"`, `data-placeholder="编辑签名，支持 HTML 格式，可粘贴或插入图片…"`)
	doc = strings.ReplaceAll(doc, "  #editor {\n    position: relative;", "  #editor {\n    --placeholder-left: 12px;\n    --placeholder-top: 10px;\n    position: relative;")
	doc = strings.ReplaceAll(doc, "    min-height: 108px;\n    padding: 2px 0 12px 0;", "    min-height: 200px;\n    padding: 10px 12px 12px 12px;")
	doc = strings.ReplaceAll(doc, "window.mygo.call('plumeSignature.Submit', snap)", "window.mygo.call('plumeSignature.Sync', snap)")
	doc = strings.ReplaceAll(doc, `
  function insertImageFile(file) {
    compressImageFile(file).then((dataURL) => {`, `
  function insertImageFile(file) {
    if (file && file.size > 5 * 1024 * 1024) {
      if (window.mygo && typeof window.mygo.call === 'function') {
        window.mygo.call('plumeSignature.Notify', '签名图片超过大小限制：单张不超过 5 MiB，单个签名合计不超过 10 MiB').catch(() => {});
      }
      return;
    }
    if (file && file.type === 'image/svg+xml') {
      if (window.mygo && typeof window.mygo.call === 'function') {
        window.mygo.call('plumeSignature.Notify', '仅支持 PNG、JPEG、GIF、WebP 和 BMP 图片').catch(() => {});
      }
      return;
    }
    compressImageFile(file).then((dataURL) => {`)
	doc = strings.ReplaceAll(doc, `    snapshot: getSnapshot,
    setSignature: setSignatureBlock,`, `    snapshot: getSnapshot,
    insertImage: function (dataURL) {
      if (!dataURL || dataURL.indexOf('data:image/') !== 0) return;
      restoreSelection();
      document.execCommand('insertHTML', false, '<img src="' + dataURL.replace(/"/g, '') + '" style="max-width:100%;height:auto;" alt="签名图片">');
      saveSelection();
      scheduleSync(true);
    },
    setSignature: setSignatureBlock,`)
	return doc
}

func (mw *managedSignatureEditorWebView) Open(initialHTML string, dark, smartisan bool) {
	if mw == nil {
		return
	}
	seq := mw.sessionSeq.Add(1)
	docHTML := buildSignatureEditorHTML(seq, mail.SignatureImagesToEditorSrc(initialHTML), dark, smartisan)
	mygo.RunOnMain(func() {
		if mw.sessionSeq.Load() != seq || mw.win == nil || mw.win.IsDestroyed() {
			return
		}
		if !mw.win.IsVisible() || mw.win.IsMinimized() || isPlatformAppHidden() {
			return
		}
		mw.mu.Lock()
		cur := mw.wv
		needCreate := cur == nil || cur.IsDestroyed()
		mw.mu.Unlock()
		if needCreate {
			bgExpr := "light-dark(#FFFFFF, #1A1B1E)"
			if smartisan {
				bgExpr = "light-dark(#FFFFFF, #25262A)"
			}
			nextWV, err := mw.win.NewWebView(mygo.WebViewOptions{
				BackgroundColor: bgExpr,
				Page: mygo.PageOptions{
					Session: mygo.NewEphemeralSession(),
				},
			})
			if err != nil {
				log.Printf("[ui] 创建签名编辑器 WebView 失败: %v", err)
				return
			}
			nextWV.Page().OnWillNavigate(func(e *mygo.NavigateEvent) {
				lowerURL := strings.ToLower(strings.TrimSpace(e.URL))
				if lowerURL == "" || strings.HasPrefix(lowerURL, "about:") ||
					strings.HasPrefix(lowerURL, mailWebViewBaseURL) ||
					strings.HasPrefix(lowerURL, "http://"+mailWebViewScheme+".localhost/") {
					return
				}
				e.PreventDefault()
			})
			mw.mu.Lock()
			if mw.sessionSeq.Load() != seq {
				mw.mu.Unlock()
				nextWV.Destroy()
				return
			}
			mw.wv = nextWV
			mw.activePage = nextWV.Page()
			cur = nextWV
			mw.mu.Unlock()
			mw.win.Update(func() {
				mw.viewSig.Set(nextWV)
			})
		}
		if cur != nil && !cur.IsDestroyed() && mw.sessionSeq.Load() == seq {
			cur.Page().LoadHTML(docHTML, mailWebViewBaseURL)
		}
	})
}

func (mw *managedSignatureEditorWebView) eval(js string) {
	if mw == nil {
		return
	}
	mw.mu.Lock()
	wv := mw.wv
	mw.mu.Unlock()
	if wv == nil || wv.IsDestroyed() {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_, _ = wv.Page().EvalContext(ctx, js)
	}()
}

func (mw *managedSignatureEditorWebView) SetTheme(dark, smartisan bool) {
	mw.eval(fmt.Sprintf("window.__plumeEditor && window.__plumeEditor.setTheme(%t, %t);", dark, smartisan))
}

func (mw *managedSignatureEditorWebView) ExecCommand(cmd, value string) {
	cmdJSON, _ := json.Marshal(cmd)
	valJSON, _ := json.Marshal(value)
	mw.eval(fmt.Sprintf("window.__plumeEditor && window.__plumeEditor.exec(%s, %s);", string(cmdJSON), string(valJSON)))
}

func (mw *managedSignatureEditorWebView) InsertImage(dataURL string) {
	valJSON, _ := json.Marshal(dataURL)
	mw.eval(fmt.Sprintf("window.__plumeEditor && window.__plumeEditor.insertImage(%s);", string(valJSON)))
}

func (mw *managedSignatureEditorWebView) ReadSnapshot(ctx context.Context) (string, bool) {
	if mw == nil {
		return "", false
	}
	mw.mu.Lock()
	wv := mw.wv
	mw.mu.Unlock()
	if wv == nil || wv.IsDestroyed() {
		return "", false
	}
	val, err := wv.Page().EvalContext(ctx, "window.__plumeEditor ? JSON.stringify(window.__plumeEditor.snapshot()) : ''")
	if err != nil {
		return "", false
	}
	raw, _ := val.(string)
	if strings.TrimSpace(raw) == "" {
		return "", false
	}
	var snap struct {
		HTML string `json:"html"`
	}
	if err := json.Unmarshal([]byte(raw), &snap); err != nil {
		return "", false
	}
	return snap.HTML, true
}
