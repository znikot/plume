package ui

import (
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	myui "github.com/egoist/mygo/ui"
)

func signatureHoverColor(smartisan bool) s.Color {
	if smartisan {
		return smCardHover
	}
	return colNavHover
}

func renderSignatureModeButton(label string, selected func() bool, onClick func()) {
	smartisan := isSmartisanUI()
	myui.Row().Style(
		s.Height(24),
		s.Padding(0, 10),
		s.Radius(6),
		centerBoth,
		s.Cursor(s.CursorPointer),
		s.Background(func() s.Color {
			if selected() {
				if smartisan {
					return smCardSelected
				}
				return colAccentSoft
			}
			return s.Transparent
		}),
		s.Hover(s.Background(signatureHoverColor(smartisan))),
	).OnClick(onClick).Children(func() {
		myui.Text(label).Style(
			s.FontSize(12),
			s.FontWeight(func() s.Weight {
				if selected() {
					return s.Medium
				}
				return s.Regular
			}),
			s.TextColor(func() s.Color {
				if selected() {
					return uiAccentCol()
				}
				return uiTextSecondaryCol()
			}),
		)
	})
}

func renderSignatureToolButton(label, tip string, icon *myui.SVG, onClick func()) {
	smartisan := isSmartisanUI()
	st := s.Of(
		s.Height(26),
		s.MinWidth(26),
		s.Padding(0, 5),
		s.Radius(6),
		centerBoth,
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(colNavHover)),
	)
	if smartisan {
		st = s.Of(s.Height(26), s.MinWidth(26), s.Padding(0, 5), centerBoth, s.Cursor(s.CursorPointer), smButtonAttr(true, 5.5, true))
	}
	myui.Row().Style(st).Tooltip(tip).OnClick(onClick).Children(func() {
		if icon != nil {
			myui.Icon(icon).Style(s.Width(14), s.Height(14), s.TextColor(uiTextSecondaryCol()))
			return
		}
		myui.Text(label).Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(uiTextSecondaryCol()))
	})
}

// renderSignatureEditor 渲染设置页的签名编辑区，支持可视化和源码两种模式。
func renderSignatureEditor(m *MailModel) {
	smartisan := isSmartisanUI()
	visualAvailable := func() bool {
		return m.signatureEditorCapable || m.signatureEditorView.Get() != nil
	}
	sourceMode := myui.NewMemo(func() bool {
		return m.signatureSourceMode.Get() || !visualAvailable()
	})

	myui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(10)).Children(func() {
		myui.Text("签名内容").Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(uiTextSecondaryCol()))
		myui.Show(visualAvailable, func() {
			myui.Row().Style(
				s.Padding(2),
				s.Gap(2),
				s.Radius(8),
				s.Align(s.Center),
				s.Background(uiMetaBg()),
				s.BorderWidth(1),
				s.BorderColor(uiBorderSubtleCol()),
			).Children(func() {
				renderSignatureModeButton("可视化", func() bool { return !m.signatureSourceMode.Get() }, func() {
					m.SetSignatureSourceMode(false)
				})
				renderSignatureModeButton("源码", func() bool { return m.signatureSourceMode.Get() }, func() {
					m.SetSignatureSourceMode(true)
				})
			})
		})
	})

	frame := s.Of(
		s.Width(s.Fill),
		s.Radius(9),
		s.Background(colCardBg),
		s.BorderWidth(1),
		s.BorderColor(colBorder),
		s.Overflow(s.Clip),
	)
	if smartisan {
		frame = s.Of(s.Width(s.Fill), smTextAreaAttr(true, 9), s.Overflow(s.Clip))
	}

	myui.Column().Style(frame).Children(func() {
		// 可视化模式的格式工具栏
		myui.Show(func() bool { return !sourceMode.Get() }, func() {
			myui.Row().Style(
				s.Width(s.Fill),
				s.Padding(5, 8),
				s.Gap(3),
				s.Align(s.Center),
				s.Wrap(true),
				s.BorderWidth(0, 0, 1, 0),
				s.BorderColor(uiBorderSubtleCol()),
				s.Background(uiMetaBg()),
			).Children(func() {
				renderSignatureToolButton("B", "加粗", icoMdBold, func() { m.ExecSignatureFormat("bold") })
				renderSignatureToolButton("I", "斜体", icoMdItalic, func() { m.ExecSignatureFormat("italic") })
				renderSignatureToolButton("U", "下划线", nil, func() { m.ExecSignatureFormat("underline") })
				renderSignatureToolButton("S", "删除线", icoMdStrikethrough, func() { m.ExecSignatureFormat("strike") })
				renderSignatureToolButton("", "无序列表", icoMdList, func() { m.ExecSignatureFormat("ul") })
				renderSignatureToolButton("", "有序列表", icoMdListOrdered, func() { m.ExecSignatureFormat("ol") })
				renderSignatureToolButton("", "链接", icoMdLink, func() { m.ExecSignatureFormat("link") })
				renderSignatureToolButton("", "插入图片", icoFileImage, func() { m.InsertSignatureImageFile() })
				renderSignatureToolButton("", "分割线", icoMdDivider, func() { m.ExecSignatureFormat("hr") })
				renderSignatureToolButton("", "清除格式", icoMdClearFormat, func() { m.ExecSignatureFormat("clear") })
			})
			myui.Box().Style(s.Width(s.Fill), s.Height(240)).Children(func() {
				myui.DynamicOn(m.signatureEditorView.Get, func(wv *mygo.WebView) {
					if wv != nil {
						myui.WebView(wv).Style(s.Width(s.Fill), s.Height(s.Fill))
					}
				})
			})
		})

		// 源码模式
		myui.Show(sourceMode, func() {
			src := myui.TextAreaBase(m.signatureText).
				Placeholder("<p>Alex Chen</p>\n<p>Product Engineering</p>")
			src.Style(
				s.Width(s.Fill),
				s.Height(272),
				s.Padding(10, 12),
				s.Background(s.Transparent),
				s.Font("ui-monospace, SFMono-Regular, Menlo, Consolas, monospace"),
				s.FontSize(12.5),
				s.LineHeight(1.55),
				s.TextColor(uiTextPrimaryCol()),
			)
			myui.Show(func() bool { return !visualAvailable() }, func() {
				myui.Text("当前环境不支持可视化编辑，只能编辑 HTML 源码").Style(
					s.Padding(0, 12, 8, 12),
					s.FontSize(11.5),
					s.TextColor(uiTextMutedCol()),
				)
			})
		})
	})
}
