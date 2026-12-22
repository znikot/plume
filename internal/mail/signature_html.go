package mail

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	stdhtml "html"
	"regexp"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

const (
	// ComposeSignatureAttr 标记写信编辑器中自动插入的签名块。
	ComposeSignatureAttr = "data-plume-signature"
	// ComposeQuoteAttr 标记写信编辑器中的引用原文块。
	ComposeQuoteAttr = "data-plume-quote"
	// ComposeQuoteScopeClass 限定引用原文样式的作用范围。发出的邮件会移除标记属性，
	// 因此样式选择器使用这个类名，发信后仍然生效。
	ComposeQuoteScopeClass = "original-mail-quote"

	signatureImageMaxBytes      = 5 << 20
	signatureImagesTotalMaxByte = 10 << 20
)

var (
	// ErrSignatureImageTooLarge 表示签名图片超过大小限制。
	ErrSignatureImageTooLarge = errors.New("签名图片超过大小限制：单张不超过 5 MiB，单个签名合计不超过 10 MiB")

	reSignatureDataURI = regexp.MustCompile(`(?i)data:(image/(?:png|jpe?g|gif|webp|bmp));base64,([A-Za-z0-9+/=\r\n\t ]+)`)
	reSignatureImgRef  = regexp.MustCompile(`(?i)(?:plume-img://|(?:plume-mail://localhost)?/inline-img/)([0-9a-f]{64})`)
	reComposeBlockAttr = regexp.MustCompile(`(?i)\s+data-plume-(?:signature|quote)\s*=\s*(?:"[^"]*"|'[^']*'|[^\s>]+)`)
)

// PlainSignatureToHTML 将旧版纯文本签名转换为保留换行的 HTML 片段。
func PlainSignatureToHTML(text string) string {
	if strings.TrimSpace(text) == "" {
		return ""
	}
	return plainTextToHTMLFragment(text)
}

// SignatureHTMLHasContent 判断 HTML 签名是否包含文字、图片、表格或分割线。
func SignatureHTMLHasContent(raw string) bool {
	return SanitizeComposeHTML(raw) != ""
}

// SignatureHTMLToPlain 将 HTML 签名转换为纯文本。
func SignatureHTMLToPlain(raw string) string {
	if strings.TrimSpace(raw) == "" {
		return ""
	}
	txt := strings.TrimSpace(HTMLToPlainText(raw))
	if txt == "" && strings.Contains(strings.ToLower(raw), "<img") {
		return "[图片]"
	}
	return txt
}

// SignatureImageStore 提供签名图片的保存与读取。
type SignatureImageStore interface {
	SaveSignatureImage(data []byte) (string, error)
	ReadSignatureImage(hash string) ([]byte, string, bool)
}

// InlineImageReader 按哈希读取邮件缓存中的内嵌图片。
type InlineImageReader func(hash string) ([]byte, string, bool)

func decodeSignatureDataURI(uri string) ([]byte, bool) {
	m := reSignatureDataURI.FindStringSubmatch(uri)
	if len(m) != 3 {
		return nil, false
	}
	payload := strings.Map(func(r rune) rune {
		switch r {
		case '\r', '\n', '\t', ' ':
			return -1
		}
		return r
	}, m[2])
	data, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		data, err = base64.RawStdEncoding.DecodeString(strings.TrimRight(payload, "="))
		if err != nil {
			return nil, false
		}
	}
	if len(data) == 0 {
		return nil, false
	}
	return data, true
}

// rewriteSignatureImages 遍历 HTML 中的 img src，按回调替换地址。
func rewriteSignatureImages(raw string, rewrite func(src string) (string, bool)) string {
	if strings.TrimSpace(raw) == "" || !strings.Contains(strings.ToLower(raw), "<img") {
		return raw
	}
	skeleton, spans := maskLargeBitmapDataURIs(raw)
	nodes, err := html.ParseFragment(strings.NewReader(skeleton), &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div})
	if err != nil {
		return raw
	}
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && strings.EqualFold(n.Data, "img") {
			for i, a := range n.Attr {
				if strings.EqualFold(a.Key, "src") {
					if next, ok := rewrite(unmaskLargeBitmapDataURIs(a.Val, spans)); ok {
						n.Attr[i].Val = next
					}
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	var buf bytes.Buffer
	for _, n := range nodes {
		walk(n)
		_ = html.Render(&buf, n)
	}
	return buf.String()
}

// StoreSignatureImages 将签名 HTML 中的 base64 图片和缓存内嵌图保存到签名图片存储，
// 并把地址统一替换为 plume-img://<sha256>。超过大小限制时返回错误。
func StoreSignatureImages(raw string, images SignatureImageStore, cached InlineImageReader) (string, error) {
	if strings.TrimSpace(raw) == "" {
		return "", nil
	}
	if images == nil {
		return raw, nil
	}
	sizes := map[string]int{}
	var limitErr error
	record := func(hash string, size int) {
		sizes[hash] = size
	}
	out := rewriteSignatureImages(raw, func(src string) (string, bool) {
		trimmed := strings.TrimSpace(src)
		lower := strings.ToLower(trimmed)
		if strings.HasPrefix(lower, "data:image/") {
			data, ok := decodeSignatureDataURI(trimmed)
			if !ok {
				return "", false
			}
			if len(data) > signatureImageMaxBytes {
				limitErr = ErrSignatureImageTooLarge
				return "", false
			}
			hash, err := images.SaveSignatureImage(data)
			if err != nil {
				if errors.Is(err, ErrSignatureImageTooLarge) || strings.Contains(err.Error(), "大小") {
					limitErr = ErrSignatureImageTooLarge
				}
				return "", false
			}
			record(hash, len(data))
			return InlineImageRefPrefix + hash, true
		}
		if m := reSignatureImgRef.FindStringSubmatch(trimmed); len(m) == 2 && reSignatureImgRef.FindString(trimmed) == trimmed {
			hash := strings.ToLower(m[1])
			if data, _, ok := images.ReadSignatureImage(hash); ok {
				record(hash, len(data))
				return InlineImageRefPrefix + hash, true
			}
			if cached != nil {
				if data, _, ok := cached(hash); ok && len(data) > 0 {
					if len(data) > signatureImageMaxBytes {
						limitErr = ErrSignatureImageTooLarge
						return "", false
					}
					if saved, err := images.SaveSignatureImage(data); err == nil {
						record(saved, len(data))
						return InlineImageRefPrefix + saved, true
					}
				}
			}
			return InlineImageRefPrefix + hash, true
		}
		return "", false
	})
	if limitErr != nil {
		return "", limitErr
	}
	total := 0
	for _, size := range sizes {
		total += size
	}
	if total > signatureImagesTotalMaxByte {
		return "", ErrSignatureImageTooLarge
	}
	return out, nil
}

// SignatureImageHashes 返回 HTML 中引用的签名图片哈希。
func SignatureImageHashes(raw string) []string {
	seen := map[string]bool{}
	var out []string
	for _, m := range reSignatureImgRef.FindAllStringSubmatch(raw, -1) {
		h := strings.ToLower(m[1])
		if !seen[h] {
			seen[h] = true
			out = append(out, h)
		}
	}
	return out
}

// SignatureImagesToEditorSrc 将 plume-img://<hash> 改为编辑器可加载的 /inline-img/<hash>。
func SignatureImagesToEditorSrc(raw string) string {
	return RewriteInlineImageRefs(raw, InlineImageURLPathPrefix)
}

// ExpandSignatureImages 将 HTML 中引用签名图片目录的 plume-img:// 引用还原为 data URI。
// 只替换 lookup 能找到的图片，其余引用保持不变。
func ExpandSignatureImages(raw string, lookup func(hash string) ([]byte, string, bool)) string {
	if lookup == nil || !strings.Contains(raw, InlineImageRefPrefix) {
		return raw
	}
	repl := []string{}
	for _, hash := range SignatureImageHashes(raw) {
		if !strings.Contains(raw, InlineImageRefPrefix+hash) {
			continue
		}
		data, ct, ok := lookup(hash)
		if !ok || len(data) == 0 {
			continue
		}
		repl = append(repl, InlineImageRefPrefix+hash, "data:"+ct+";base64,"+base64.StdEncoding.EncodeToString(data))
	}
	if len(repl) == 0 {
		return raw
	}
	return strings.NewReplacer(repl...).Replace(raw)
}

// SignatureImageHash 返回图片内容的 SHA-256 哈希。
func SignatureImageHash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

const signatureDividerHTML = `<hr align="left" width="56" size="1" noshade="noshade" color="#D1D5DB" style="border:none;border-top:1px solid #D1D5DB;height:1px;width:56px;margin:0 0 10px 0;text-align:left;background:transparent;">`

// BuildComposeSignatureBlock 生成插入写信编辑器的签名块。
func BuildComposeSignatureBlock(sigHTML string) string {
	sig := strings.TrimSpace(sigHTML)
	if sig == "" {
		return ""
	}
	return `<div><br></div><div ` + ComposeSignatureAttr + `="1" style="margin:16px 0 18px 0;">` +
		signatureDividerHTML +
		`<div>` + sig + `</div></div>`
}

// scopeQuoteCSS 将原邮件 <style> 中的选择器限定在引用块内部。
func scopeQuoteCSS(css, scope string) string {
	css = regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(css, "")
	if reUnsafeCSSExpr.MatchString(css) {
		css = regexp.MustCompile(`(?i)(?:expression\s*\([^)]*\)|javascript\s*:|vbscript\s*:|behavior\s*:[^;]*|-moz-binding\s*:[^;]*|@import[^;]*;)`).ReplaceAllString(css, "")
	}
	var b strings.Builder
	i := 0
	for i < len(css) {
		open := strings.IndexByte(css[i:], '{')
		if open < 0 {
			break
		}
		open += i
		selector := strings.TrimSpace(css[i:open])
		// 找到匹配的右括号，支持 @media 嵌套
		depth := 1
		j := open + 1
		for j < len(css) && depth > 0 {
			switch css[j] {
			case '{':
				depth++
			case '}':
				depth--
			}
			j++
		}
		body := css[open+1 : max(open+1, j-1)]
		lowerSel := strings.ToLower(selector)
		switch {
		case strings.HasPrefix(lowerSel, "@media") || strings.HasPrefix(lowerSel, "@supports"):
			b.WriteString(selector + "{" + scopeQuoteCSS(body, scope) + "}")
		case strings.HasPrefix(lowerSel, "@"):
			// 字体、关键帧等规则原样保留
			b.WriteString(selector + "{" + body + "}")
		default:
			parts := strings.Split(selector, ",")
			scoped := make([]string, 0, len(parts))
			for _, p := range parts {
				p = strings.TrimSpace(p)
				if p == "" {
					continue
				}
				lp := strings.ToLower(p)
				switch {
				case lp == "html" || lp == "body" || lp == ":root" || lp == "html body":
					scoped = append(scoped, scope)
				case strings.HasPrefix(lp, "body ") || strings.HasPrefix(lp, "html "):
					rest := strings.TrimSpace(p[strings.IndexByte(p, ' '):])
					scoped = append(scoped, scope+" "+rest)
				case p == scope || strings.HasPrefix(p, scope+" ") || strings.HasPrefix(p, scope+".") || strings.HasPrefix(p, scope+":") || strings.HasPrefix(p, scope+"["):
					scoped = append(scoped, p)
				default:
					scoped = append(scoped, scope+" "+p)
				}
			}
			if len(scoped) > 0 {
				b.WriteString(strings.Join(scoped, ", ") + "{" + body + "}")
			}
		}
		i = j
	}
	return b.String()
}

// BuildComposeQuoteBlock 生成插入写信编辑器的引用原文块，样式与发信时的引用排版一致。
func BuildComposeQuoteBlock(quoteHeader, forwardMeta, origHTML, origPlain string, isForward bool) string {
	styles, origBody := ExtractEmailHTMLFragment(origHTML)
	if origBody == "" {
		if plain := strings.TrimSpace(origPlain); plain != "" {
			origBody = plainTextToHTMLFragment(plain)
		}
	}
	if origBody == "" && strings.TrimSpace(forwardMeta) == "" {
		return ""
	}
	origBody = RewriteInlineImageRefs(origBody, InlineImageURLPathPrefix)
	var b strings.Builder
	b.WriteString(`<div ` + ComposeQuoteAttr + `="1" class="` + ComposeQuoteScopeClass + `">`)
	if styles != "" {
		inner := reStyleBlock.ReplaceAllString(styles, "$0")
		inner = strings.TrimSpace(inner)
		inner = regexp.MustCompile(`(?is)</?style[^>]*>`).ReplaceAllString(inner, "")
		if scoped := scopeQuoteCSS(inner, "."+ComposeQuoteScopeClass); strings.TrimSpace(scoped) != "" {
			b.WriteString("<style>" + scoped + "</style>")
		}
	}
	if isForward {
		b.WriteString(`<div class="plume-quote-block" style="margin-top:16px;padding-top:12px;border-top:1px solid #E5E7EB;">`)
		if hdr := strings.TrimSpace(quoteHeader); hdr != "" {
			b.WriteString("<div style=\"font-size:12.5px;font-weight:600;color:#4F46E5;margin-bottom:6px;\">")
			b.WriteString(stdhtml.EscapeString(hdr))
			b.WriteString("</div>")
		}
		if meta := strings.TrimSpace(forwardMeta); meta != "" {
			b.WriteString("<div style=\"font-size:12.5px;color:#595959;background:#F8F9FB;padding:10px 12px;border-radius:8px;margin-bottom:14px;line-height:1.6;\">")
			b.WriteString(plainTextToHTMLFragment(meta))
			b.WriteString("</div>")
		}
		if origBody != "" {
			b.WriteString("<div>")
			b.WriteString(origBody)
			b.WriteString("</div>")
		}
		b.WriteString("</div>")
	} else {
		b.WriteString(`<div class="plume-quote-block" style="margin-top:16px;">`)
		if hdr := strings.TrimSpace(quoteHeader); hdr != "" {
			b.WriteString("<div style=\"font-size:12.5px;color:#4F46E5;margin-bottom:8px;\">")
			b.WriteString(stdhtml.EscapeString(hdr))
			b.WriteString("</div>")
		}
		b.WriteString("<blockquote style=\"margin:0;padding:0 0 0 12px;border-left:2px solid #C7D2FE;\">")
		b.WriteString(origBody)
		b.WriteString("</blockquote></div>")
	}
	b.WriteString("</div>")
	return b.String()
}

var reUnresolvedCIDImage = regexp.MustCompile(`(?is)<img\b[^>]*\bsrc\s*=\s*(?:"cid:[^"]*"|'cid:[^']*'|cid:[^\s>]+)[^>]*>`)

// RemoveUnresolvedCIDImages 移除引用 cid: 的图片。这类地址依赖邮件 MIME 中的内嵌部件，
// 签名从其他客户端粘贴过来时通常没有对应部件，编辑器和收件方都无法显示，只会留下裂图。
func RemoveUnresolvedCIDImages(raw string) string {
	if !strings.Contains(strings.ToLower(raw), "cid:") {
		return raw
	}
	return reUnresolvedCIDImage.ReplaceAllString(raw, "")
}

// ComposeHTMLHasBlock 判断编辑器 HTML 是否包含指定标记的块。
func ComposeHTMLHasBlock(raw, attr string) bool {
	return regexp.MustCompile(`(?i)` + regexp.QuoteMeta(attr) + `\s*=`).MatchString(raw)
}

// StripComposeBlockMarkers 移除签名块和引用块的标记属性，保留内容。
func StripComposeBlockMarkers(raw string) string {
	if !strings.Contains(raw, "data-plume-signature") && !strings.Contains(raw, "data-plume-quote") {
		return raw
	}
	return reComposeBlockAttr.ReplaceAllString(raw, "")
}

// SanitizeComposeEditorHTML 净化写信编辑器内容，并保留签名块、引用块标记及引用块内限定作用域的样式。
func SanitizeComposeEditorHTML(raw string) string {
	if strings.TrimSpace(raw) == "" {
		return ""
	}
	skeleton, spans := maskLargeBitmapDataURIs(raw)

	// 先取出引用块内的样式，净化后再放回，避免被通用净化逻辑删除。
	type savedStyle struct {
		token string
		css   string
	}
	var styles []savedStyle
	skeleton = protectQuoteStyles(skeleton, func(css string) string {
		token := fmt.Sprintf("PLUMEQUOTESTYLE%dTOKEN", len(styles))
		css = strings.ReplaceAll(css, "[data-plume-quote]", "."+ComposeQuoteScopeClass)
		styles = append(styles, savedStyle{token: token, css: scopeQuoteCSS(css, "."+ComposeQuoteScopeClass)})
		return token
	})

	// 标记属性临时改为普通 class，净化后再恢复。
	skeleton = regexp.MustCompile(`(?i)\sdata-plume-signature\s*=\s*(?:"[^"]*"|'[^']*')`).ReplaceAllString(skeleton, ` data-keep-sig="1"`)
	skeleton = regexp.MustCompile(`(?i)\sdata-plume-quote\s*=\s*(?:"[^"]*"|'[^']*')`).ReplaceAllString(skeleton, ` data-keep-quote="1"`)

	doc, err := html.Parse(strings.NewReader("<!doctype html><html><body>" + skeleton + "</body></html>"))
	if err != nil {
		return ""
	}
	restoreMarkers(doc)
	sanitizeComposeNode(doc)
	body := findHTMLNode(doc, "body")
	if body == nil || !hasMeaningfulComposeContent(body) {
		return ""
	}
	var buf bytes.Buffer
	for c := body.FirstChild; c != nil; c = c.NextSibling {
		_ = html.Render(&buf, c)
	}
	out := unmaskLargeBitmapDataURIs(buf.String(), spans)
	out = strings.ReplaceAll(out, ` data-keep-sig="1"`, ` `+ComposeSignatureAttr+`="1"`)
	out = strings.ReplaceAll(out, ` data-keep-quote="1"`, ` `+ComposeQuoteAttr+`="1"`)
	for _, st := range styles {
		out = strings.ReplaceAll(out, st.token, "<style>"+st.css+"</style>")
	}
	return strings.TrimSpace(out)
}

// restoreMarkers 将临时标记属性从会被删除的属性中保留下来：转换为不会被删除的属性名。
func restoreMarkers(n *html.Node) {
	if n.Type == html.ElementNode {
		for i, a := range n.Attr {
			switch strings.ToLower(a.Key) {
			case "data-keep-sig":
				n.Attr[i] = html.Attribute{Key: "data-keep-sig", Val: "1"}
			}
		}
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		restoreMarkers(c)
	}
}

var reStyleElement = regexp.MustCompile(`(?is)<style[^>]*>(.*?)</style>`)

// protectQuoteStyles 将引用块中的 style 内容替换为占位文本。
func protectQuoteStyles(raw string, save func(css string) string) string {
	lower := strings.ToLower(raw)
	idx := strings.Index(lower, ComposeQuoteAttr)
	if idx < 0 || !strings.Contains(lower, "<style") {
		return raw
	}
	// 引用块位于内容末尾，从引用块标记所在标签开始处理其中的样式。
	start := strings.LastIndex(raw[:idx], "<")
	if start < 0 {
		start = idx
	}
	head := raw[:start]
	tail := reStyleElement.ReplaceAllStringFunc(raw[start:], func(block string) string {
		m := reStyleElement.FindStringSubmatch(block)
		if len(m) != 2 {
			return ""
		}
		return save(m[1])
	})
	return head + tail
}

func hasAttr(n *html.Node, key string) bool {
	for _, a := range n.Attr {
		if strings.EqualFold(a.Key, key) {
			return true
		}
	}
	return false
}

func insideQuoteBlock(n *html.Node) bool {
	for p := n; p != nil; p = p.Parent {
		if p.Type == html.ElementNode && hasAttr(p, ComposeQuoteAttr) {
			return true
		}
	}
	return false
}

func nodeText(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(x *html.Node) {
		if x.Type == html.TextNode {
			b.WriteString(x.Data)
		}
		for c := x.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return b.String()
}

// WrapIntegratedComposeHTML 将一体化编辑器的内容包装为完整的 HTML 邮件，并移除签名块和引用块的标记属性。
func WrapIntegratedComposeHTML(editorHTML string) string {
	return wrapIntegratedComposeHTML(editorHTML, false)
}

// WrapIntegratedComposeDraftHTML 将一体化编辑器的内容包装为草稿 HTML，保留签名块和引用块的标记，
// 以便重新打开草稿时恢复签名和附带原文的开关状态。
func WrapIntegratedComposeDraftHTML(editorHTML string) string {
	return wrapIntegratedComposeHTML(editorHTML, true)
}

func wrapIntegratedComposeHTML(editorHTML string, keepMarkers bool) string {
	clean := strings.TrimSpace(RemoveUnresolvedCIDImages(SanitizeComposeEditorHTML(editorHTML)))
	if clean == "" {
		return ""
	}
	if !keepMarkers {
		clean = StripComposeBlockMarkers(clean)
	} else {
		clean = ensureQuoteScopeClass(clean)
	}
	var styles strings.Builder
	body := reStyleBlock.ReplaceAllStringFunc(clean, func(block string) string {
		styles.WriteString(block)
		styles.WriteString("\n")
		return ""
	})
	var b strings.Builder
	b.WriteString("<!doctype html><html><head><meta charset=\"utf-8\">")
	if styles.Len() > 0 {
		b.WriteString("\n")
		b.WriteString(styles.String())
	}
	b.WriteString("</head><body style=\"margin:0;padding:0;font-family:-apple-system,BlinkMacSystemFont,'PingFang SC','Microsoft YaHei',sans-serif;font-size:14px;line-height:1.65;color:#171717;\">")
	b.WriteString(strings.TrimSpace(body))
	b.WriteString("</body></html>")
	return b.String()
}

// RestoreDraftQuoteStyles 把草稿 HTML 文档 <head> 中限定在引用块内的样式移回引用块，
// 使草稿重新载入正文编辑器后保留原文排版。
func RestoreDraftQuoteStyles(raw string) string {
	if !strings.Contains(raw, ComposeQuoteAttr) || !strings.Contains(strings.ToLower(raw), "<head") {
		return raw
	}
	headEnd := strings.Index(strings.ToLower(raw), "</head>")
	if headEnd < 0 {
		return raw
	}
	head := raw[:headEnd]
	var moved strings.Builder
	head = reStyleElement.ReplaceAllStringFunc(head, func(block string) string {
		if strings.Contains(block, "."+ComposeQuoteScopeClass) || strings.Contains(block, "["+ComposeQuoteAttr+"]") {
			moved.WriteString(block)
			return ""
		}
		return block
	})
	if moved.Len() == 0 {
		return raw
	}
	out := head + raw[headEnd:]
	loc := reQuoteBlockOpenTag.FindStringIndex(out)
	if loc == nil {
		return raw
	}
	return out[:loc[1]] + moved.String() + out[loc[1]:]
}

// ensureQuoteScopeClass 保证引用块带有样式作用域类名。
func ensureQuoteScopeClass(raw string) string {
	return reQuoteBlockOpenTag.ReplaceAllStringFunc(raw, func(tag string) string {
		if strings.Contains(tag, ComposeQuoteScopeClass) {
			return tag
		}
		if loc := reClassAttr.FindStringSubmatchIndex(tag); loc != nil {
			return tag[:loc[3]] + tag[loc[2]:loc[3]] + " " + ComposeQuoteScopeClass + tag[loc[3]:]
		}
		return strings.TrimSuffix(tag, ">") + ` class="` + ComposeQuoteScopeClass + `">`
	})
}

var (
	reQuoteBlockOpenTag = regexp.MustCompile(`(?i)<div[^>]*\sdata-plume-quote\s*=\s*"[^"]*"[^>]*>`)
	reClassAttr         = regexp.MustCompile(`(?i)\sclass\s*=\s*"([^"]*)"`)
)

var _ = fmt.Sprintf
