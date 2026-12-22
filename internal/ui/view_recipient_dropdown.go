package ui

import (
	"strconv"
	"strings"

	"github.com/KevinXC5/plume/internal/mail"
	s "github.com/egoist/mygo/style"
	myui "github.com/egoist/mygo/ui"
)

func isRecipientSeparator(r rune) bool {
	return r == ';' || r == '；' || r == ',' || r == '，'
}

func endsWithRecipientSeparator(raw string) bool {
	trimmed := strings.TrimRight(raw, " \t\n")
	if trimmed == "" {
		return false
	}
	runes := []rune(trimmed)
	return isRecipientSeparator(runes[len(runes)-1])
}

func containsRecipientSeparator(raw string) bool {
	return strings.ContainsAny(raw, ";；,，")
}

// recipientLooksComplete 判断一段文本是否是完整的邮箱地址，或“姓名 <邮箱>”。
func recipientLooksComplete(raw string) bool {
	addr := strings.TrimSpace(extractEmailAddr(strings.TrimSpace(raw)))
	at := strings.LastIndex(addr, "@")
	if at <= 0 || at == len(addr)-1 || strings.ContainsAny(addr, " \t") {
		return false
	}
	return strings.Contains(addr[at+1:], ".")
}

// splitRecipientField 把收件人字段拆成已确定的联系人和仍在输入的片段。
// 分隔符之后的内容视为已确定。外部写入的完整地址（例如回复时带入的收件人）也显示为已确定的联系人。
func splitRecipientField(raw string, commitTrailingAddress bool) ([]string, string) {
	parts := strings.FieldsFunc(raw, isRecipientSeparator)
	var items []string
	for _, p := range parts {
		if s := strings.TrimSpace(p); s != "" {
			items = append(items, s)
		}
	}
	if len(items) == 0 {
		return nil, ""
	}
	if endsWithRecipientSeparator(raw) {
		return items, ""
	}
	last := items[len(items)-1]
	if commitTrailingAddress && recipientLooksComplete(last) {
		return items, ""
	}
	return items[:len(items)-1], strings.TrimLeft(last, " ")
}

func joinRecipientField(chips []string, draft string) string {
	var b strings.Builder
	for _, chip := range chips {
		b.WriteString(chip)
		b.WriteString("; ")
	}
	b.WriteString(draft)
	return b.String()
}

type recipientChipView struct {
	Index int
	Token string
}

func (m *MailModel) recipientChipLabel(token string) string {
	addr := strings.TrimSpace(extractEmailAddr(token))
	if name := strings.TrimSpace(extractDisplayName(token)); name != "" && !strings.EqualFold(name, addr) && strings.Contains(token, "<") {
		return name
	}
	for _, c := range m.knownContacts.Get() {
		if strings.EqualFold(c.Email, addr) && strings.TrimSpace(c.Name) != "" {
			return c.Name
		}
	}
	if addr != "" {
		return addr
	}
	return token
}

// renderComposeRecipientRow 带联系人自动补全下拉列表的收件人 / 抄送输入行。
// 已确定的联系人以 chip 显示，chip 上有删除按钮；输入框为空时按 Backspace 删除最后一个 chip。
func renderComposeRecipientRow(m *MailModel, label, placeholder string, sig *myui.Signal[string]) {
	smartisan := isSmartisanUI()

	initialChips, initialDraft := splitRecipientField(sig.Peek(), true)
	chips := myui.NewSignalFunc(initialChips, func(a, b []string) bool {
		if len(a) != len(b) {
			return false
		}
		for i := range a {
			if a[i] != b[i] {
				return false
			}
		}
		return true
	})
	draft := myui.NewSignal(initialDraft)
	// 按位置区分 chip，同一个地址出现多次时也能各自显示和删除。
	chipViews := myui.NewMemoFunc(func() []recipientChipView {
		list := chips.Get()
		out := make([]recipientChipView, len(list))
		for i, token := range list {
			out[i] = recipientChipView{Index: i, Token: token}
		}
		return out
	}, func(a, b []recipientChipView) bool {
		if len(a) != len(b) {
			return false
		}
		for i := range a {
			if a[i] != b[i] {
				return false
			}
		}
		return true
	})
	written := joinRecipientField(initialChips, initialDraft)

	publish := func() {
		written = joinRecipientField(chips.Peek(), draft.Peek())
		if sig.Peek() != written {
			sig.Set(written)
		}
	}
	loadExternal := func(raw string) {
		nextChips, nextDraft := splitRecipientField(raw, true)
		chips.Set(nextChips)
		draft.Set(nextDraft)
		// 保留外部写入的原始文本，发送时按分隔符解析即可。
		written = raw
	}

	myui.Watch(sig.Get, func(next, _ string) {
		if next == written {
			return
		}
		loadExternal(next)
	})

	commitDraftText := func(text string) {
		if !containsRecipientSeparator(text) {
			draft.Set(text)
			publish()
			return
		}
		parts := strings.FieldsFunc(text, isRecipientSeparator)
		next := append([]string(nil), chips.Peek()...)
		rest := ""
		limit := len(parts)
		if !endsWithRecipientSeparator(text) && len(parts) > 0 {
			rest = strings.TrimLeft(parts[len(parts)-1], " ")
			limit--
		}
		for _, p := range parts[:limit] {
			if s := strings.TrimSpace(p); s != "" {
				next = append(next, s)
			}
		}
		chips.Set(next)
		draft.Set(rest)
		publish()
	}

	myui.Watch(draft.Get, func(next, prev string) {
		if next == prev {
			return
		}
		if joinRecipientField(chips.Peek(), next) == written && !containsRecipientSeparator(next) {
			return
		}
		commitDraftText(next)
	})

	commitDraft := func() {
		text := strings.TrimSpace(draft.Peek())
		if text == "" {
			return
		}
		chips.Set(append(append([]string(nil), chips.Peek()...), text))
		draft.Set("")
		publish()
	}

	removeChip := func(index int) {
		list := chips.Peek()
		if index < 0 || index >= len(list) {
			return
		}
		next := append([]string(nil), list[:index]...)
		next = append(next, list[index+1:]...)
		chips.Set(next)
		publish()
	}

	suggestions := myui.NewMemoFunc(func() []ContactEntry {
		return m.SuggestRecipientContacts(sig.Get())
	}, nil)
	dismissed := myui.NewSignal(false)
	highlight := myui.NewSignal(0)
	open := myui.NewMemo(func() bool {
		return len(suggestions.Get()) > 0 && !dismissed.Get()
	})

	popupOpen := myui.NewSignal(false)
	myui.Watch(open.Get, func(next, _ bool) {
		popupOpen.Set(next)
	})
	myui.Watch(popupOpen.Get, func(next, prev bool) {
		if prev && !next && open.Peek() {
			dismissed.Set(true)
		}
	})

	myui.Watch(draft.Get, func(next, prev string) {
		if next == prev {
			return
		}
		dismissed.Set(false)
		highlight.Set(0)
	})

	choose := func(entry ContactEntry) {
		chips.Set(append(append([]string(nil), chips.Peek()...), entry.Email))
		draft.Set("")
		publish()
		dismissed.Set(true)
		highlight.Set(0)
	}

	var input myui.Element
	var field myui.Element
	myui.Row().Style(s.Width(s.Fill), s.MinHeight(33), s.Align(s.Center), s.Gap(10)).Children(func() {
		myui.Text(label).Style(s.Width(52), s.NoShrink(true), s.FontSize(12.5), s.TextColor(uiTextMutedCol()))
		field = myui.Row().Style(
			s.Width(s.Fill),
			s.Grow(1),
			s.MinWidth(0),
			s.MinHeight(33),
			s.Align(s.Center),
			s.Gap(4),
			s.Wrap(true),
			s.Padding(3, 0),
		).Children(func() {
			myui.For(chipViews, func(item recipientChipView) string {
				return strconv.Itoa(item.Index) + "\x00" + item.Token
			}, func(item recipientChipView) {
				chip := item.Token
				chipIndex := item.Index
				bg := colMetaCardBg
				border := colBorder
				if smartisan {
					bg = smCardElevated
					border = smBorderStrong
				}
				myui.Row().Style(
					s.Height(24),
					s.Padding(0, 3, 0, 8),
					s.Radius(12),
					s.Gap(4),
					s.Align(s.Center),
					s.NoShrink(true),
					s.Background(bg),
					s.BorderWidth(1),
					s.BorderColor(border),
				).Tooltip(extractEmailAddr(chip)).Children(func() {
					myui.Text(func() string { return m.recipientChipLabel(chip) }).Style(
						s.FontSize(12.5),
						s.TextColor(uiTextPrimaryCol()),
						s.SingleLine(true),
					)
					myui.Row().Style(
						s.Width(16),
						s.Height(16),
						s.Radius(8),
						centerBoth,
						s.NoShrink(true),
						s.Cursor(s.CursorPointer),
						s.Hover(s.Background(colDangerSoft)),
					).KeepFocus().Label(func() string { return "删除 " + m.recipientChipLabel(chip) }).OnClick(func() {
						list := chips.Peek()
						if chipIndex >= 0 && chipIndex < len(list) && list[chipIndex] == chip {
							removeChip(chipIndex)
							return
						}
						for i, item := range list {
							if item == chip {
								removeChip(i)
								break
							}
						}
					}).Children(func() {
						myui.Icon(icoClose).Style(s.Width(10), s.Height(10), s.TextColor(uiTextMutedCol()))
					})
				})
			})

			input = myui.TextInputBase(draft).
				Placeholder(func() string {
					if len(chips.Get()) > 0 {
						return ""
					}
					return placeholder
				}).
				OnTextKey(func(k myui.TextKey) bool {
					if k.Mods != 0 {
						return false
					}
					list := m.SuggestRecipientContacts(sig.Peek())
					dropdown := len(list) > 0 && !dismissed.Peek()
					idx := highlight.Peek()
					if idx < 0 || idx >= len(list) {
						idx = 0
					}
					switch k.Key {
					case myui.KeyDown:
						if dropdown {
							highlight.Set((idx + 1) % len(list))
							return true
						}
					case myui.KeyUp:
						if dropdown {
							highlight.Set((idx - 1 + len(list)) % len(list))
							return true
						}
					case myui.KeyEnter, myui.KeyTab:
						if dropdown {
							choose(list[idx])
							return true
						}
						if k.Key == myui.KeyEnter && strings.TrimSpace(k.Text()) != "" {
							commitDraft()
							return true
						}
					case myui.KeyEscape:
						if dropdown {
							dismissed.Set(true)
							return true
						}
					case myui.KeyBackspace:
						if k.Text() == "" && len(chips.Peek()) > 0 {
							removeChip(len(chips.Peek()) - 1)
							return true
						}
					}
					return false
				}).
				Style(
					s.Grow(1),
					s.MinWidth(120),
					s.FontSize(13),
					s.TextColor(uiTextPrimaryCol()),
					s.Background(s.Transparent),
				).
				OnFocus(func(focused bool) {
					if focused {
						dismissed.Set(false)
						return
					}
					dismissed.Set(true)
					if recipientLooksComplete(draft.Peek()) {
						commitDraft()
					}
				})
			input.Label(placeholder)
		})
	})
	// 点击 chip 旁边的空白区域时，把焦点交给输入框，方便继续输入或用 Backspace 删除。
	field.OnClick(func() {
		input.Focus()
	})

	myui.Show(open, func() {
		myui.PopoverBase(field, popupOpen, func(panel myui.Element) {
			panel.KeepFocus()
			bg := colCardBg
			border := colBorder
			if smartisan {
				bg = smCardElevated
				border = smBorderStrong
			}
			panel.Style(
				s.Padding(4),
				s.Radius(9),
				s.Background(bg),
				s.BorderWidth(1),
				s.BorderColor(border),
				s.Shadow(s.BoxShadow{X: 0, Y: 6, Blur: 20, Color: s.RGBA(0, 0, 0, 0.16)}),
			)
			myui.Column().Style(s.Width(s.Fill), s.Gap(1)).Children(func() {
				myui.For(suggestions, func(c ContactEntry) string {
					return c.Email + "|" + c.Name + "|" + c.Group + "|" + strconv.FormatBool(c.Starred)
				}, func(c ContactEntry) {
					entry := c
					index := myui.NewMemo(func() bool {
						list := suggestions.Get()
						hi := highlight.Get()
						if hi < 0 || hi >= len(list) {
							hi = 0
						}
						return hi < len(list) && list[hi].Email == entry.Email && list[hi].Name == entry.Name
					})
					avBg, avFg, avBorder := avatarColorsFor(entry.Email)
					hoverBg := colAccentSoft
					if smartisan {
						hoverBg = smCardHover
					}
					myui.Row().Style(
						s.Width(s.Fill),
						s.Height(34),
						s.Padding(0, 8),
						s.Radius(7),
						s.Gap(8),
						s.Align(s.Center),
						s.Cursor(s.CursorPointer),
						s.Background(func() s.Color {
							if index.Get() {
								return hoverBg
							}
							return s.Transparent
						}),
						s.Hover(s.Background(hoverBg)),
					).OnHover(func(in bool) {
						if !in {
							return
						}
						for i, item := range suggestions.Peek() {
							if item.Email == entry.Email && item.Name == entry.Name {
								highlight.Set(i)
								break
							}
						}
					}).OnClick(func() {
						choose(entry)
					}).Children(func() {
						myui.Row().Style(
							s.Width(20), s.Height(20), s.Radius(10), centerBoth, s.NoShrink(true),
							s.Background(avBg), s.BorderWidth(1), s.BorderColor(avBorder),
						).Children(func() {
							myui.Text(mail.AvatarInitials(entry.Name, entry.Email)).Style(
								s.FontSize(9.5), s.FontWeight(s.Semibold), s.TextColor(avFg),
							)
						})
						if entry.Starred {
							myui.Icon(icoStarFilled).Style(s.Width(11), s.Height(11), s.TextColor(colAccentAmber), s.NoShrink(true))
						}
						name := entry.Name
						if name == "" {
							name = entry.Email
						}
						myui.Text(name).Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(uiTextPrimaryCol()), s.SingleLine(true), s.NoShrink(true))
						if groups := mail.ParseContactGroups(entry.Group); len(groups) > 0 {
							myui.Row().Style(
								s.Height(17), s.Padding(0, 6), centerBoth, s.NoShrink(true),
								smMiniTagAttr(smartisan, colAccentBlue, colAccentSoft, 4),
							).Children(func() {
								myui.Text(groups[0]).Style(s.FontSize(10), s.FontWeight(s.Medium), s.TextColor(uiAccentCol()))
							})
						}
						myui.Text(entry.Email).Style(
							s.FontSize(11.5), s.TextColor(uiTextMutedCol()), s.SingleLine(true), s.MinWidth(0), s.Grow(1),
						)
					})
				})
			})
		}, myui.Placement{Side: myui.SideBottom, Offset: 4, MatchWidth: true})
	})
}
