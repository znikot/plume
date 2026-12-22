package ui

import (
	"context"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/egoist/mygo"

	"github.com/KevinXC5/plume/internal/mail"
	"github.com/KevinXC5/plume/internal/store"
)

var reEditorInlineImageSrc = regexp.MustCompile(`(?i)(?:plume-mail://localhost)?/inline-img/([0-9a-f]{64})`)

// signatureConfigHTML 返回签名配置对应的 HTML。旧版纯文本签名按纯文本转义。
func signatureConfigHTML(cfg store.AccountSignature) string {
	if cfg.IsHTML() {
		return strings.TrimSpace(cfg.HTML)
	}
	return mail.PlainSignatureToHTML(cfg.Text)
}

func (m *MailModel) signatureImageStore() *store.Store {
	if m.engine == nil {
		return nil
	}
	return m.engine.Store()
}

func (m *MailModel) cachedInlineImage(hash string) ([]byte, string, bool) {
	if m.engine == nil {
		return nil, "", false
	}
	path, ct, ok := m.engine.ResolveInlineImage(hash)
	if !ok {
		return nil, "", false
	}
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 {
		return nil, "", false
	}
	return data, ct, true
}

// signatureSourceFromEditor 将可视化编辑器的 HTML 转为源码形式：图片地址使用 plume-img:// 引用。
func signatureSourceFromEditor(raw string) string {
	return reEditorInlineImageSrc.ReplaceAllString(raw, mail.InlineImageRefPrefix+"$1")
}

// rememberSignatureDraft 记录当前账号尚未保存的签名编辑内容。
func (m *MailModel) rememberSignatureDraft() {
	id := m.resolveSignatureEditAccountID()
	if id == "" || m.signatureDrafts == nil {
		return
	}
	m.signatureDrafts[id] = m.signatureText.Peek()
	m.signatureDraftEnabled[id] = m.signatureEnabled.Peek()
}

// syncSignatureEditorSnapshot 在保存或切换到源码前读取可视化编辑器的最新内容。
func (m *MailModel) syncSignatureEditorSnapshot(done func()) {
	if m.signatureSourceMode.Peek() || m.onReadSignatureEditor == nil || m.signatureEditorView.Peek() == nil {
		done()
		return
	}
	read := m.onReadSignatureEditor
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
		defer cancel()
		htmlStr, ok := read(ctx)
		m.dispatch(func() {
			if ok {
				m.signatureText.Set(signatureSourceFromEditor(htmlStr))
			}
			done()
		})
	}()
}

func (m *MailModel) reloadSignatureEditor() {
	m.signatureEditorSeq.Set(m.signatureEditorSeq.Peek() + 1)
}

// SetSignatureSourceMode 在可视化与源码模式之间切换，并同步内容。
func (m *MailModel) SetSignatureSourceMode(source bool) {
	if source == m.signatureSourceMode.Peek() {
		return
	}
	if source {
		m.syncSignatureEditorSnapshot(func() {
			src := m.signatureText.Peek()
			clean := mail.SanitizeComposeHTML(src)
			if strings.Contains(strings.ToLower(src), "<style") {
				m.Notify("签名中的 <style> 样式不会保留，请改用内联样式")
			}
			_ = clean
			m.signatureText.Set(signatureSourceFromEditor(src))
			m.signatureSourceMode.Set(true)
		})
		return
	}
	src := m.signatureText.Peek()
	clean := mail.SanitizeComposeHTML(src)
	if signatureContentChangedBySanitize(src, clean) {
		m.Notify("已移除签名中不安全或不支持的内容")
	}
	stored := clean
	if st := m.signatureImageStore(); st != nil {
		if next, err := mail.StoreSignatureImages(clean, st, m.cachedInlineImage); err == nil {
			stored = next
		} else if errors.Is(err, mail.ErrSignatureImageTooLarge) {
			m.Notify(err.Error())
			return
		}
	}
	m.signatureText.Set(stored)
	m.signatureSourceMode.Set(false)
	m.reloadSignatureEditor()
}

func signatureContentChangedBySanitize(src, clean string) bool {
	lower := strings.ToLower(src)
	for _, bad := range []string{"<script", "<iframe", "javascript:", "onerror=", "onclick=", "<style"} {
		if strings.Contains(lower, bad) {
			return true
		}
	}
	return false
}

// cleanupSignatureImages 删除不再被任何账号签名引用的图片。
func (m *MailModel) cleanupSignatureImages() {
	st := m.signatureImageStore()
	if st == nil {
		return
	}
	keep := map[string]bool{}
	for _, cfg := range m.accountSignatures.Peek() {
		for _, h := range mail.SignatureImageHashes(cfg.HTML) {
			keep[h] = true
		}
	}
	for _, draft := range m.signatureDrafts {
		for _, h := range mail.SignatureImageHashes(draft) {
			keep[h] = true
		}
	}
	_ = st.CleanupSignatureImages(keep)
}

// InsertSignatureImageFile 打开文件选择器，把本地图片插入签名编辑器。
func (m *MailModel) InsertSignatureImageFile() {
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:   m.win,
			Title:    "选择签名图片",
			Multiple: false,
			Filters: []mygo.FileFilter{
				{Name: "图片", Extensions: []string{"png", "jpg", "jpeg", "gif", "webp", "bmp"}},
			},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		path := paths[0]
		fi, err := os.Stat(path)
		if err != nil || fi.IsDir() {
			return
		}
		if fi.Size() > store.SignatureImageMaxBytes {
			m.dispatch(func() { m.Notify(mail.ErrSignatureImageTooLarge.Error()) })
			return
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return
		}
		ct := ""
		switch strings.ToLower(filepath.Ext(path)) {
		case ".png":
			ct = "image/png"
		case ".jpg", ".jpeg":
			ct = "image/jpeg"
		case ".gif":
			ct = "image/gif"
		case ".webp":
			ct = "image/webp"
		case ".bmp":
			ct = "image/bmp"
		default:
			m.dispatch(func() { m.Notify("仅支持 PNG、JPEG、GIF、WebP 和 BMP 图片") })
			return
		}
		dataURL := "data:" + ct + ";base64," + base64.StdEncoding.EncodeToString(data)
		m.dispatch(func() {
			if m.signatureSourceMode.Peek() || m.signatureEditorView.Peek() == nil {
				src := dataURL
				if st := m.signatureImageStore(); st != nil {
					hash, err := st.SaveSignatureImage(data)
					if err != nil {
						m.Notify("插入签名图片失败：" + err.Error())
						return
					}
					src = mail.InlineImageRefPrefix + hash
				}
				cur := m.signatureText.Peek()
				tag := `<img src="` + src + `" alt="签名图片">`
				if cur != "" && !strings.HasSuffix(cur, "\n") {
					cur += "\n"
				}
				m.signatureText.Set(cur + tag)
				if st := m.signatureImageStore(); st != nil {
					if _, err := mail.StoreSignatureImages(m.signatureText.Peek(), st, m.cachedInlineImage); errors.Is(err, mail.ErrSignatureImageTooLarge) {
						m.signatureText.Set(strings.TrimSuffix(strings.TrimSuffix(cur+tag, tag), "\n"))
						m.Notify(err.Error())
					}
				}
				return
			}
			if m.onInsertSignatureImage != nil {
				m.onInsertSignatureImage(dataURL)
			}
		})
	}()
}

// ExecSignatureFormat 向签名可视化编辑器下发格式命令。
func (m *MailModel) ExecSignatureFormat(cmd string) {
	val := ""
	if cmd == "link" {
		clip := strings.TrimSpace(mygo.Clipboard.ReadText())
		low := strings.ToLower(clip)
		if strings.HasPrefix(low, "http://") || strings.HasPrefix(low, "https://") || strings.HasPrefix(low, "mailto:") {
			val = clip
		}
	}
	if m.onExecSignatureEditorCmd != nil {
		m.onExecSignatureEditorCmd(cmd, val)
	}
}
