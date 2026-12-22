package ui

import (
	"regexp"
	"strings"

	"github.com/KevinXC5/plume/internal/mail"
	"github.com/KevinXC5/plume/internal/store"
)

// composeBodyReservedLines 是空白正文预留的两行。
const composeBodyReservedLines = "<div><br></div><div><br></div>"

var (
	reDraftBodyOpen = regexp.MustCompile(`(?is)<body\b[^>]*>`)
	reBlankLineDiv  = regexp.MustCompile(`(?is)<(?:div|p)(?:\s[^>]*)?>\s*(?:<br\s*/?>\s*)?</(?:div|p)>|<br\s*/?>`)
	reHTMLTag       = regexp.MustCompile(`(?is)<[^>]*>`)
	reBlankMedia    = regexp.MustCompile(`(?is)<(?:img|table|hr|video|audio)\b`)
)

// ensureDraftBodyReservedLines 在重新打开正文为空的草稿时，补足正文预留的两行空白。
// 签名块前面自带的一行空白属于签名，不计入正文预留的两行。
func ensureDraftBodyReservedLines(raw string) string {
	contentStart := 0
	if loc := reDraftBodyOpen.FindStringIndex(raw); loc != nil {
		contentStart = loc[1]
	}
	rest := raw[contentStart:]
	end := len(rest)
	sigAt := -1
	if loc := reSignatureBlockOpen.FindStringIndex(rest); loc != nil {
		sigAt = loc[0]
		end = loc[0]
	}
	if loc := reQuoteBlockOpen.FindStringIndex(rest); loc != nil && loc[0] < end {
		end = loc[0]
	}
	prefix := rest[:end]
	if reBlankMedia.MatchString(prefix) {
		return raw
	}
	text := reHTMLTag.ReplaceAllString(prefix, "")
	text = strings.NewReplacer("&nbsp;", " ", "\u00a0", " ", "\u200b", "").Replace(text)
	if strings.TrimSpace(text) != "" {
		return raw
	}

	spacer := 0
	if sigAt >= 0 && sigAt == end && reLeadingSpacer.MatchString(prefix) {
		spacer = 1
	}
	blanks := len(reBlankLineDiv.FindAllString(prefix, -1))
	desired := 2 + spacer
	if blanks >= desired {
		return raw
	}
	return raw[:contentStart] + strings.Repeat("<div><br></div>", desired-blanks) + rest
}

var (
	reSignatureBlockOpen = regexp.MustCompile(`(?is)<div[^>]*\sdata-plume-signature\s*=\s*"[^"]*"[^>]*>`)
	reQuoteBlockOpen     = regexp.MustCompile(`(?is)<div[^>]*\sdata-plume-quote\s*=\s*"[^"]*"[^>]*>`)
	reLeadingSpacer      = regexp.MustCompile(`(?is)<div>\s*<br\s*/?>\s*</div>\s*$`)
)

// accountSignatureHTML 返回账号签名的 HTML，旧版纯文本签名转换为 HTML。
func accountSignatureHTML(cfg store.AccountSignature) string {
	return signatureConfigHTML(cfg)
}

// composeSignatureBlockFor 返回指定账号签名对应的编辑器签名块。
func (m *MailModel) composeSignatureBlockFor(acctID string) string {
	cfg, ok := m.AccountSignatureFor(acctID)
	if !ok {
		return ""
	}
	return mail.BuildComposeSignatureBlock(mail.RemoveUnresolvedCIDImages(mail.SignatureImagesToEditorSrc(accountSignatureHTML(cfg))))
}

// composeQuoteBlock 返回当前回复或转发的引用原文块。
func (m *MailModel) composeQuoteBlock() string {
	isForward := m.composeTitle.Peek() == "转发"
	plain := m.composeQuotedBody.Peek()
	meta := m.composeQuotedMeta.Peek()
	if isForward && meta != "" && strings.HasPrefix(strings.TrimSpace(plain), strings.TrimSpace(meta)) {
		plain = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(plain), strings.TrimSpace(meta)))
	}
	return mail.BuildComposeQuoteBlock(
		m.composeQuotedHeader.Peek(),
		meta,
		m.composeQuotedHTML.Peek(),
		plain,
		isForward,
	)
}

func (m *MailModel) composeHasQuoteSource() bool {
	return strings.TrimSpace(m.composeQuotedBody.Peek()) != "" || strings.TrimSpace(m.composeQuotedHTML.Peek()) != ""
}

// findBlockRange 返回带标记的 div 块在 HTML 中的起止位置，按嵌套层级匹配结束标签。
func findBlockRange(src string, open *regexp.Regexp) (int, int, bool) {
	loc := open.FindStringIndex(src)
	if loc == nil {
		return 0, 0, false
	}
	lower := strings.ToLower(src)
	depth := 0
	i := loc[0]
	for i < len(src) {
		nextOpen := strings.Index(lower[i:], "<div")
		nextClose := strings.Index(lower[i:], "</div>")
		if nextClose < 0 {
			return loc[0], len(src), true
		}
		if nextOpen >= 0 && nextOpen < nextClose {
			pos := i + nextOpen
			if pos+4 < len(lower) {
				c := lower[pos+4]
				if c == '>' || c == ' ' || c == '\n' || c == '\t' || c == '\r' {
					depth++
				}
			}
			i = pos + 4
			continue
		}
		depth--
		i += nextClose + len("</div>")
		if depth == 0 {
			return loc[0], i, true
		}
	}
	return loc[0], len(src), true
}

func removeHTMLBlock(src string, open *regexp.Regexp, dropSpacer bool) string {
	start, end, ok := findBlockRange(src, open)
	if !ok {
		return src
	}
	before := src[:start]
	if dropSpacer {
		if loc := reLeadingSpacer.FindStringIndex(before); loc != nil {
			before = before[:loc[0]]
		}
	}
	return before + src[end:]
}

func replaceOrInsertSignature(src, block string) string {
	src = removeHTMLBlock(src, reSignatureBlockOpen, true)
	if block == "" {
		return src
	}
	if start, _, ok := findBlockRange(src, reQuoteBlockOpen); ok {
		return src[:start] + block + src[start:]
	}
	return src + block
}

func replaceOrInsertQuote(src, block string) string {
	src = removeHTMLBlock(src, reQuoteBlockOpen, false)
	return src + block
}

func (m *MailModel) richComposeEditorActive() bool {
	return m.onSetComposeEditorBlock != nil && (m.composeEditorCapable || m.composeEditorView.Peek() != nil)
}

// applyComposeSignatureBlock 将当前邮件的签名块更新为指定内容；block 为空时移除。
func (m *MailModel) applyComposeSignatureBlock(block string) {
	if m.richComposeEditorActive() {
		m.composeBodyHTML.Set(replaceOrInsertSignature(m.composeBodyHTML.Peek(), mail.SignatureImagesToEditorSrc(block)))
		m.onSetComposeEditorBlock("signature", block)
		return
	}
	plain := m.syncFallbackEdits()
	plain = stripPlainIntegratedBlocks(plain, m.composePlainSigBlock, m.composePlainQuoteBlock)
	sigPlain := ""
	if block != "" {
		sigPlain = plainSignatureDivider + "\n" + m.composeSigText.Peek()
	}
	m.composePlainSigBlock = sigPlain
	m.composeBody.Set(joinPlainIntegratedBlocks(plain, m.composePlainSigBlock, m.composePlainQuoteBlock))
	m.composeBodyHTML.Set(replaceOrInsertSignature(m.composeBodyHTML.Peek(), mail.SignatureImagesToEditorSrc(block)))
	m.rememberFallbackSnapshot()
}

// applyComposeQuoteBlock 更新当前邮件的引用块；block 为空时移除。
func (m *MailModel) applyComposeQuoteBlock(block string) {
	if m.richComposeEditorActive() {
		m.composeBodyHTML.Set(replaceOrInsertQuote(m.composeBodyHTML.Peek(), mail.SignatureImagesToEditorSrc(block)))
		m.onSetComposeEditorBlock("quote", block)
		return
	}
	plain := m.syncFallbackEdits()
	plain = stripPlainIntegratedBlocks(plain, m.composePlainSigBlock, m.composePlainQuoteBlock)
	quotePlain := ""
	if block != "" {
		quotePlain = plainQuoteText(m)
		if quotePlain == "" && m.composeSavedQuoteBlock != "" {
			quotePlain = strings.TrimSpace(mail.HTMLToPlainText(block))
		}
	}
	m.composePlainQuoteBlock = quotePlain
	m.composeBody.Set(joinPlainIntegratedBlocks(plain, m.composePlainSigBlock, m.composePlainQuoteBlock))
	m.composeBodyHTML.Set(replaceOrInsertQuote(m.composeBodyHTML.Peek(), mail.SignatureImagesToEditorSrc(block)))
	m.rememberFallbackSnapshot()
}

func plainQuoteText(m *MailModel) string {
	var b strings.Builder
	if h := strings.TrimSpace(m.composeQuotedHeader.Peek()); h != "" {
		b.WriteString(h)
		b.WriteString("\n")
	}
	body := m.composeQuotedBody.Peek()
	if m.composeTitle.Peek() == "转发" {
		b.WriteString(body)
	} else {
		for _, line := range strings.Split(body, "\n") {
			b.WriteString("> ")
			b.WriteString(line)
			b.WriteString("\n")
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

func stripPlainIntegratedBlocks(body, sig, quote string) string {
	if quote != "" {
		if idx := strings.LastIndex(body, quote); idx >= 0 {
			body = strings.TrimRight(body[:idx], "\n") + body[idx+len(quote):]
		}
	}
	if sig != "" {
		if idx := strings.LastIndex(body, sig); idx >= 0 {
			body = strings.TrimRight(body[:idx], "\n") + body[idx+len(sig):]
		}
	}
	return body
}

func joinPlainIntegratedBlocks(body, sig, quote string) string {
	out := strings.TrimRight(body, "\n")
	for _, block := range []string{sig, quote} {
		if block == "" {
			continue
		}
		if out != "" {
			out += "\n\n"
		}
		out += block
	}
	return out
}

// prepareIntegratedComposeContent 在打开写信窗口时，把签名和引用原文放入正文内容。
func (m *MailModel) prepareIntegratedComposeContent() {
	m.composePlainSigBlock = ""
	m.composePlainQuoteBlock = ""
	m.composeSavedQuoteBlock = ""
	m.composeDraftQuote.Set(false)
	bodyHTML := strings.TrimSpace(m.composeBodyHTML.Peek())
	bodyPlain := m.composeBody.Peek()
	if bodyHTML == "" && strings.TrimSpace(bodyPlain) != "" {
		bodyHTML = mail.PlainSignatureToHTML(bodyPlain)
	}

	sigBlock := ""
	if m.composeSigEnabled.Peek() {
		fromID := m.resolveComposeFromID(m.composeFromID.Peek())
		sigBlock = m.composeSignatureBlockFor(fromID)
		if sigBlock == "" {
			m.composeSigEnabled.Set(false)
		}
	}
	quoteBlock := ""
	if m.composeIncludeQuote.Peek() && m.composeHasQuoteSource() {
		quoteBlock = m.composeQuoteBlock()
	}

	htmlOut := bodyHTML
	if strings.TrimSpace(bodyHTML) == "" && strings.TrimSpace(bodyPlain) == "" {
		// 正文预留两行空白，方便在签名和引用原文之前输入正文。
		htmlOut = composeBodyReservedLines
	}
	if sigBlock != "" {
		htmlOut = replaceOrInsertSignature(htmlOut, mail.SignatureImagesToEditorSrc(sigBlock))
	}
	if quoteBlock != "" {
		htmlOut = replaceOrInsertQuote(htmlOut, mail.SignatureImagesToEditorSrc(quoteBlock))
	}
	m.composeBodyHTML.Set(htmlOut)

	plain := bodyPlain
	if sigBlock != "" {
		m.composePlainSigBlock = plainSignatureDivider + "\n" + strings.TrimSpace(m.composeSigText.Peek())
	}
	if quoteBlock != "" {
		m.composePlainQuoteBlock = plainQuoteText(m)
	}
	m.composeBody.Set(joinPlainIntegratedBlocks(plain, m.composePlainSigBlock, m.composePlainQuoteBlock))
	m.rememberFallbackSnapshot()
}

func (m *MailModel) rememberFallbackSnapshot() {
	m.composeFallbackPlain = m.composeBody.Peek()
}

// syncFallbackEdits 在纯文本降级编辑器中修改了内容后，把修改同步到一体化 HTML，
// 使随后切换签名或引用时不会丢失用户输入。返回当前纯文本内容。
func (m *MailModel) syncFallbackEdits() string {
	plain := m.composeBody.Peek()
	if plain != m.composeFallbackPlain {
		m.composeBodyHTML.Set(m.rebuildFallbackHTML(plain))
		m.composeFallbackPlain = plain
	}
	return plain
}

// fallbackIntegratedHTML 返回纯文本降级编辑器对应的一体化 HTML。
// 内容未在文本框中修改时直接使用已生成的 HTML，保留签名格式、图片和引用原文的表格与样式；
// 修改过时按文本框中的当前内容重建，并保留未修改的签名块和引用块的 HTML。
func (m *MailModel) fallbackIntegratedHTML() string {
	plain := m.composeBody.Peek()
	if plain == m.composeFallbackPlain && strings.TrimSpace(m.composeBodyHTML.Peek()) != "" {
		return m.composeBodyHTML.Peek()
	}
	if strings.TrimSpace(m.composeBodyHTML.Peek()) == "" && m.composePlainSigBlock == "" && m.composePlainQuoteBlock == "" &&
		!m.composeSigEnabled.Peek() && !m.composeIncludeQuote.Peek() {
		return mail.PlainSignatureToHTML(plain)
	}
	return m.rebuildFallbackHTML(plain)
}

func lastPlainDivider(text string) (int, int) {
	best, size := -1, 0
	for _, d := range []string{plainSignatureDivider, "\n---\n", "\n---"} {
		idx := strings.LastIndex(text, d)
		if d != plainSignatureDivider && strings.HasPrefix(d, "\n") && idx >= 0 {
			idx++
		}
		if idx > best {
			best = idx
			size = len(strings.TrimPrefix(d, "\n"))
		}
	}
	if best == 0 && strings.HasPrefix(text, "---") {
		return 0, 3
	}
	return best, size
}

func htmlBlockInnerSignature(block string) string {
	if i := strings.Index(strings.ToLower(block), "<hr"); i >= 0 {
		if j := strings.Index(block[i:], ">"); j >= 0 {
			return block[i+j+1:]
		}
	}
	return block
}

func htmlBlock(src string, open *regexp.Regexp) string {
	start, end, ok := findBlockRange(src, open)
	if !ok {
		return ""
	}
	return src[start:end]
}

func (m *MailModel) rebuildFallbackHTML(plain string) string {
	currentHTML := m.composeBodyHTML.Peek()
	rest := strings.TrimRight(plain, "\n")

	quoteHTML := ""
	if m.composeIncludeQuote.Peek() {
		quotePlain := m.composePlainQuoteBlock
		storedQuote := htmlBlock(currentHTML, reQuoteBlockOpen)
		if storedQuote == "" {
			storedQuote = m.composeSavedQuoteBlock
		}
		if storedQuote == "" && m.composeHasQuoteSource() {
			storedQuote = mail.SignatureImagesToEditorSrc(m.composeQuoteBlock())
		}
		if quotePlain != "" {
			if idx := strings.LastIndex(rest, quotePlain); idx >= 0 && strings.TrimSpace(rest[idx+len(quotePlain):]) == "" {
				rest = strings.TrimRight(rest[:idx], "\n")
				quoteHTML = storedQuote
			} else if hdr := strings.TrimSpace(m.composeQuotedHeader.Peek()); hdr != "" && strings.Contains(rest, hdr) {
				idx := strings.LastIndex(rest, hdr)
				edited := strings.TrimSpace(rest[idx:])
				rest = strings.TrimRight(rest[:idx], "\n")
				quoteHTML = `<div ` + mail.ComposeQuoteAttr + `="1" class="` + mail.ComposeQuoteScopeClass + `"><blockquote style="margin:0;padding:0 0 0 12px;border-left:2px solid #C7D2FE;">` + mail.PlainSignatureToHTML(edited) + `</blockquote></div>`
			}
		} else if storedQuote != "" && m.composeDraftQuote.Peek() {
			quoteHTML = storedQuote
		}
	}

	sigHTML := ""
	if m.composeSigEnabled.Peek() {
		storedSig := htmlBlock(currentHTML, reSignatureBlockOpen)
		if storedSig == "" {
			storedSig = m.composeSignatureBlockFor(m.resolveComposeFromID(m.composeFromID.Peek()))
		}
		sigPlain := m.composePlainSigBlock
		matched := false
		if sigPlain != "" {
			if idx := strings.LastIndex(rest, sigPlain); idx >= 0 && strings.TrimSpace(rest[idx+len(sigPlain):]) == "" {
				rest = strings.TrimRight(rest[:idx], "\n")
				sigHTML = storedSig
				matched = true
			}
		}
		if !matched {
			idx, dividerLen := lastPlainDivider(rest)
			if idx >= 0 {
				edited := strings.TrimSpace(rest[idx+dividerLen:])
				rest = strings.TrimRight(rest[:idx], "\n")
				if edited != "" {
					if storedSig != "" && strings.TrimSpace(mail.SignatureHTMLToPlain(htmlBlockInnerSignature(storedSig))) == edited {
						sigHTML = storedSig
					} else {
						sigHTML = mail.BuildComposeSignatureBlock(mail.PlainSignatureToHTML(edited))
					}
				}
			}
		}
	}

	bodyHTML := ""
	if strings.TrimSpace(rest) != "" {
		bodyHTML = mail.BuildComposedEmailHTMLRich("", rest, "", "", "", "", "", false)
		if _, frag := mail.ExtractEmailHTMLFragment(bodyHTML); frag != "" {
			bodyHTML = frag
		}
	}
	out := bodyHTML
	if sigHTML != "" {
		if !strings.HasPrefix(strings.TrimSpace(sigHTML), "<div><br") {
			sigHTML = "<div><br></div>" + sigHTML
		}
		out = replaceOrInsertSignature(out, sigHTML)
	}
	if quoteHTML != "" {
		out = replaceOrInsertQuote(out, quoteHTML)
	}
	return out
}

// syncComposeBlockState 根据编辑器快照同步签名和引用开关，用户删除对应块后开关显示为关闭。
func (m *MailModel) syncComposeBlockState(hasSig, hasQuote *bool) {
	if !m.composeOpen.Peek() {
		return
	}
	if hasSig != nil && !*hasSig && m.composeSigEnabled.Peek() && m.composeBlocksReady {
		m.composeSigEnabled.Set(false)
	}
	if hasQuote != nil && !*hasQuote && m.composeIncludeQuote.Peek() && (m.composeHasQuoteSource() || m.composeDraftQuote.Peek()) && m.composeBlocksReady {
		m.composeIncludeQuote.Set(false)
	}
}

// SetComposeIncludeQuote 切换「附带原文」，并在正文编辑器中插入或移除引用块。
func (m *MailModel) SetComposeIncludeQuote(include bool) {
	m.composeIncludeQuote.Set(include)
	if include {
		if m.composeHasQuoteSource() {
			m.applyComposeQuoteBlock(m.composeQuoteBlock())
			return
		}
		if m.composeSavedQuoteBlock != "" {
			m.applyComposeQuoteBlock(m.composeSavedQuoteBlock)
		}
		return
	}
	if start, end, ok := findBlockRange(m.composeBodyHTML.Peek(), reQuoteBlockOpen); ok {
		m.composeSavedQuoteBlock = m.composeBodyHTML.Peek()[start:end]
	}
	m.applyComposeQuoteBlock("")
}

// integratedPlainWithQuotePrefix 生成纯文本版本，并为回复引用块中的原文添加 "> " 前缀。
func integratedPlainWithQuotePrefix(editorHTML, fallback string) string {
	start, end, ok := findBlockRange(editorHTML, reQuoteBlockOpen)
	if !ok {
		return fallback
	}
	before := strings.TrimSpace(mail.HTMLToPlainText(editorHTML[:start]))
	quote := strings.TrimSpace(mail.HTMLToPlainText(editorHTML[start:end]))
	after := strings.TrimSpace(mail.HTMLToPlainText(editorHTML[end:]))
	var quoted []string
	lines := strings.Split(quote, "\n")
	for i, line := range lines {
		if i == 0 {
			quoted = append(quoted, line)
			continue
		}
		quoted = append(quoted, "> "+line)
	}
	parts := []string{}
	for _, p := range []string{before, strings.Join(quoted, "\n"), after} {
		if p != "" {
			parts = append(parts, p)
		}
	}
	return strings.Join(parts, "\n\n")
}

// expandComposeInlineImages 还原正文中引用的邮件缓存图片和签名图片。
func (m *MailModel) expandComposeInlineImages(htmlStr string) string {
	if !strings.Contains(htmlStr, mail.InlineImageRefPrefix) {
		return htmlStr
	}
	if m.engine != nil {
		htmlStr = m.engine.ExpandInlineImages(htmlStr)
	}
	if st := m.signatureImageStore(); st != nil {
		htmlStr = mail.ExpandSignatureImages(htmlStr, st.ReadSignatureImage)
	}
	return htmlStr
}
