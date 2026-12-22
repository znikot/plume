package mail

// IconPreset 描述自定义 IMAP 账号可选的一个预设品牌图标。
type IconPreset struct {
	ID    ProviderType
	Label string
}

// IconPresets 返回自定义 IMAP 账号可选的预设图标，覆盖常见的国内外主流邮箱品牌。
func IconPresets() []IconPreset {
	return []IconPreset{
		{ProviderIMAP, "通用"},
		{ProviderGmail, "Gmail"},
		{ProviderOutlook, "Outlook"},
		{ProviderICloud, "iCloud"},
		{"yahoo", "Yahoo"},
		{"proton", "Proton"},
		{"zoho", "Zoho"},
		{"fastmail", "Fastmail"},
		{"aol", "AOL"},
		{"gmx", "GMX"},
		{"mailcom", "mail.com"},
		{"yandex", "Yandex"},
		{"mailru", "Mail.ru"},
		{"tuta", "Tuta"},
		{ProviderQQ, "QQ"},
		{"exmail", "企业邮"},
		{Provider163, "163"},
		{"126", "126"},
		{"sina", "新浪"},
		{"sohu", "搜狐"},
		{"aliyun", "阿里"},
		{"139", "139"},
		{"189", "189"},
	}
}

// IconPresetTypes 返回自定义 IMAP 账号可选的预设图标标识。
func IconPresetTypes() []ProviderType {
	presets := IconPresets()
	out := make([]ProviderType, 0, len(presets))
	for _, p := range presets {
		out = append(out, p.ID)
	}
	return out
}

// NormalizeIconPreset 校验并回退无效的预设图标值。
func NormalizeIconPreset(pt ProviderType) ProviderType {
	for _, p := range IconPresetTypes() {
		if p == pt {
			return p
		}
	}
	return ProviderIMAP
}

// AccountBadgeProvider 返回账号在侧栏与列表中应展示的 Logo 服务商类型。
func AccountBadgeProvider(acct AccountConfig) ProviderType {
	if acct.Provider == ProviderIMAP {
		if acct.IconPreset == "" {
			return ProviderIMAP
		}
		return NormalizeIconPreset(acct.IconPreset)
	}
	return acct.Provider
}

// normalizeAccountIconPreset 规范自定义 IMAP 账号的图标预设，其它类型清空该字段。
func normalizeAccountIconPreset(cfg *AccountConfig) {
	if cfg == nil {
		return
	}
	if cfg.Provider != ProviderIMAP {
		cfg.IconPreset = ""
		return
	}
	if cfg.IconPreset == "" {
		cfg.IconPreset = ProviderIMAP
		return
	}
	cfg.IconPreset = NormalizeIconPreset(cfg.IconPreset)
}
