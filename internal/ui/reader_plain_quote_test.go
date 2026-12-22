package ui

import (
	"strings"
	"testing"
)

func TestSplitPlainBodyMainAndQuote(t *testing.T) {
	cases := []struct {
		name      string
		body      string
		wantMain  string
		wantQuote string
	}{
		{
			name:      "qq original",
			body:      "请查收附件。\n\n------------------ 原始邮件 ------------------\n发件人: a@example.com\n发送时间: 2026年1月1日\n\n原文内容",
			wantMain:  "请查收附件。",
			wantQuote: "原始邮件",
		},
		{
			name:      "reply attribution",
			body:      "收到，谢谢。\n\n在 2026年12月5日，同事写道：\n> 请确认下周排期。",
			wantMain:  "收到，谢谢。",
			wantQuote: "写道",
		},
		{
			name:      "quoted lines",
			body:      "好的。\n\n> 历史内容\n> 第二行",
			wantMain:  "好的。",
			wantQuote: "> 历史内容",
		},
		{
			name:     "no quote",
			body:     "普通正文\n\n第二段",
			wantMain: "普通正文\n\n第二段",
		},
		{
			name:      "forwarded content at beginning",
			body:      "------------------ 原始邮件 ------------------\n发件人: a@example.com\n发送时间: 2026年1月1日\n\n原文内容",
			wantMain:  "",
			wantQuote: "原始邮件",
		},
		{
			name:      "outlook original message at beginning",
			body:      "-----Original Message-----\nFrom: a@example.com\nSent: Monday\n\n原文内容",
			wantMain:  "",
			wantQuote: "Original Message",
		},
		{
			name:      "quoted lines at beginning",
			body:      "> 历史内容\n> 第二行",
			wantMain:  "",
			wantQuote: "> 历史内容",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			main, quote := splitPlainBodyMainAndQuote(tc.body)
			if main != tc.wantMain {
				t.Fatalf("main=%q want %q", main, tc.wantMain)
			}
			if tc.wantQuote == "" {
				if quote != "" {
					t.Fatalf("unexpected quote %q", quote)
				}
				return
			}
			if !strings.Contains(quote, tc.wantQuote) {
				t.Fatalf("quote=%q should contain %q", quote, tc.wantQuote)
			}
		})
	}
}
