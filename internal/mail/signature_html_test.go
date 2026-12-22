package mail

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"
)

type memSignatureImages struct {
	files map[string][]byte
}

func (m *memSignatureImages) SaveSignatureImage(data []byte) (string, error) {
	if len(data) > signatureImageMaxBytes {
		return "", ErrSignatureImageTooLarge
	}
	hash := SignatureImageHash(data)
	if m.files == nil {
		m.files = map[string][]byte{}
	}
	m.files[hash] = data
	return hash, nil
}

func (m *memSignatureImages) ReadSignatureImage(hash string) ([]byte, string, bool) {
	data, ok := m.files[hash]
	return data, "image/png", ok
}

func TestPlainSignatureToHTMLEscapesText(t *testing.T) {
	got := PlainSignatureToHTML("Alex <Chen> & Co\n第二行")
	if !strings.Contains(got, "Alex &lt;Chen&gt; &amp; Co") || !strings.Contains(got, "<br>") {
		t.Fatalf("旧版纯文本签名应转义并保留换行，实际=%q", got)
	}
	if SignatureHTMLToPlain(got) != "Alex <Chen> & Co\n第二行" {
		t.Fatalf("纯文本往返应保持原内容，实际=%q", SignatureHTMLToPlain(got))
	}
}

func TestSignatureHTMLSanitizeAndImageOnly(t *testing.T) {
	dirty := `<p><b>Alex</b> <a href="https://example.com">主页</a></p><script>alert(1)</script><img src="https://example.com/a.png" onerror="alert(1)"><a href="javascript:alert(1)">x</a><table><tr><td>表格</td></tr></table>`
	clean := SanitizeComposeHTML(dirty)
	for _, bad := range []string{"<script", "onerror", "javascript:"} {
		if strings.Contains(clean, bad) {
			t.Fatalf("签名净化应移除 %s，实际=%q", bad, clean)
		}
	}
	for _, want := range []string{"<b>Alex</b>", `href="https://example.com"`, "<table>", "https://example.com/a.png"} {
		if !strings.Contains(clean, want) {
			t.Fatalf("签名净化应保留 %s，实际=%q", want, clean)
		}
	}
	if !SignatureHTMLHasContent(`<img src="plume-img://` + strings.Repeat("a", 64) + `">`) {
		t.Fatal("只有图片的签名应视为已配置")
	}
	if SignatureHTMLToPlain(`<img src="plume-img://`+strings.Repeat("a", 64)+`">`) != "[图片]" {
		t.Fatal("只有图片的签名的纯文本应表示为 [图片]")
	}
}

func TestStoreSignatureImagesUsesReferences(t *testing.T) {
	png := makeE2ETestPNG()
	uri := "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)
	images := &memSignatureImages{}
	out, err := StoreSignatureImages(`<p>Alex</p><img src="`+uri+`">`, images, nil)
	if err != nil {
		t.Fatal(err)
	}
	hash := SignatureImageHash(png)
	if strings.Contains(out, "base64") || !strings.Contains(out, InlineImageRefPrefix+hash) {
		t.Fatalf("保存后的签名应只包含 plume-img 引用，实际=%q", out)
	}
	if _, ok := images.files[hash]; !ok {
		t.Fatal("签名图片应写入图片存储")
	}
	editor := SignatureImagesToEditorSrc(out)
	if !strings.Contains(editor, InlineImageURLPathPrefix+hash) {
		t.Fatalf("编辑器中应使用 /inline-img/ 地址，实际=%q", editor)
	}
	expanded := ExpandSignatureImages(out, images.ReadSignatureImage)
	if !strings.Contains(expanded, "data:image/png;base64,") {
		t.Fatalf("发信前应把签名图片还原为图片数据，实际=%q", expanded)
	}
	mimeMsg, err := BuildRFC2822Message("Me", "me@example.com", SendRequest{To: []string{"you@example.com"}, Subject: "sig", BodyText: "sig", BodyHTML: WrapIntegratedComposeHTML(BuildComposeSignatureBlock(expanded))})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(mimeMsg), "multipart/related") || !strings.Contains(string(mimeMsg), "Content-ID: <plume-img-") {
		t.Fatalf("发出的 MIME 应把签名图片转为 cid 内嵌部件")
	}

	big := append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, signatureImageMaxBytes)...)
	_, err = StoreSignatureImages(`<img src="data:image/png;base64,`+base64.StdEncoding.EncodeToString(big)+`">`, images, nil)
	if !errors.Is(err, ErrSignatureImageTooLarge) {
		t.Fatalf("超过 5 MiB 的签名图片应被拒绝，实际 err=%v", err)
	}
}

func makeE2ETestPNG() []byte {
	return []byte{
		0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52,
		0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01, 0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4,
		0x89, 0x00, 0x00, 0x00, 0x0d, 0x49, 0x44, 0x41, 0x54, 0x78, 0x9c, 0x63, 0xf8, 0xcf, 0xc0, 0xf0,
		0x1f, 0x00, 0x05, 0x00, 0x01, 0xff, 0x89, 0x99, 0x3d, 0x1d, 0x00, 0x00, 0x00, 0x00, 0x49, 0x45,
		0x4e, 0x44, 0xae, 0x42, 0x60, 0x82,
	}
}

func TestHTMLSignatureKeepsOwnFormattingAndDropsUnresolvedCIDImages(t *testing.T) {
	sig := `<table><tbody><tr><td><img src="cid:07504A1FA9994D5F9ADF" class="inline-image"><img src="plume-img://` + strings.Repeat("a", 64) + `"></td><td><h4 style="font-size: 14px; margin: 0px">姓名</h4></td></tr></tbody></table>`
	block := BuildComposeSignatureBlock(sig)
	if strings.Contains(block, "color:#595959") || strings.Contains(block, "font-size:13px") {
		t.Fatalf("签名块不应覆盖 HTML 签名自身的字号和颜色，实际=%q", block)
	}
	if !strings.Contains(block, "<table>") || !strings.Contains(block, "<h4") {
		t.Fatalf("签名块应保留 HTML 表格和标题，实际=%q", block)
	}
	cleaned := RemoveUnresolvedCIDImages(sig)
	if strings.Contains(cleaned, "cid:") {
		t.Fatalf("无法加载的 cid 图片应被移除，实际=%q", cleaned)
	}
	if !strings.Contains(cleaned, "plume-img://") {
		t.Fatalf("可显示的签名图片应保留，实际=%q", cleaned)
	}
	sent := WrapIntegratedComposeHTML("<div>正文</div>" + block)
	if strings.Contains(strings.ToLower(sent), "src=\"cid:07504") {
		t.Fatalf("发出的邮件不应包含无法显示的 cid 图片，实际=%q", sent)
	}
	if !strings.Contains(sent, "<table>") {
		t.Fatalf("发出的邮件应保留签名表格，实际=%q", sent)
	}
}

func TestIntegratedComposeBlocksKeepMarkersAndScopedStyles(t *testing.T) {
	quote := BuildComposeQuoteBlock("在昨天，产品团队写道：", "", `<html><head><style>table{border-collapse:collapse} td{border:1px solid #333} body{color:#222}</style></head><body><table><tr><td>593.61</td></tr></table></body></html>`, "", false)
	content := "<div>收到</div>" + BuildComposeSignatureBlock("<b>Alex</b>") + quote
	editor := SanitizeComposeEditorHTML(content)
	if !ComposeHTMLHasBlock(editor, ComposeSignatureAttr) || !ComposeHTMLHasBlock(editor, ComposeQuoteAttr) {
		t.Fatalf("编辑状态应保留签名和引用标记，实际=%q", editor)
	}
	if strings.Index(editor, "Alex") > strings.Index(editor, ComposeQuoteAttr) {
		t.Fatal("签名块应位于引用块之前")
	}
	sent := WrapIntegratedComposeHTML(editor)
	if strings.Contains(sent, "data-plume-signature") || strings.Contains(sent, "data-plume-quote") {
		t.Fatalf("发出的邮件应移除标记属性，实际=%q", sent)
	}
	if !strings.Contains(sent, "."+ComposeQuoteScopeClass+" table{border-collapse:collapse}") || !strings.Contains(sent, `class="`+ComposeQuoteScopeClass+`"`) {
		t.Fatalf("发出的邮件应保留限定在引用块内的原文样式，实际=%q", sent)
	}
	if strings.Contains(sent, "."+ComposeQuoteScopeClass+" ."+ComposeQuoteScopeClass) {
		t.Fatalf("重复净化不应重复限定样式选择器，实际=%q", sent)
	}
	if !strings.Contains(sent, "<table>") || !strings.Contains(sent, "border-left: 2px solid #C7D2FE") || !strings.Contains(sent, "<hr ") {
		t.Fatalf("发出的邮件应保留表格、引用竖线和签名分割线，实际=%q", sent)
	}

	draft := WrapIntegratedComposeDraftHTML(editor)
	if !ComposeHTMLHasBlock(draft, ComposeSignatureAttr) || !ComposeHTMLHasBlock(draft, ComposeQuoteAttr) {
		t.Fatalf("草稿应保留标记，实际=%q", draft)
	}
	reopened := SanitizeComposeEditorHTML(RestoreDraftQuoteStyles(draft))
	if !strings.Contains(reopened, "."+ComposeQuoteScopeClass+" table") {
		t.Fatalf("重新打开草稿应保留引用原文样式，实际=%q", reopened)
	}
	again := WrapIntegratedComposeDraftHTML(RestoreDraftQuoteStyles(draft))
	if !strings.Contains(again, "."+ComposeQuoteScopeClass+" table") {
		t.Fatalf("再次保存草稿应保留引用原文样式，实际=%q", again)
	}
}
