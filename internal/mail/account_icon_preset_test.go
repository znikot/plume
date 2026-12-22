package mail

import "testing"

func TestAccountBadgeProvider(t *testing.T) {
	if got := AccountBadgeProvider(AccountConfig{Provider: ProviderGmail}); got != ProviderGmail {
		t.Fatalf("gmail badge=%q", got)
	}
	if got := AccountBadgeProvider(AccountConfig{
		Provider: ProviderIMAP, IconPreset: ProviderQQ,
	}); got != ProviderQQ {
		t.Fatalf("imap+qq preset=%q", got)
	}
	if got := AccountBadgeProvider(AccountConfig{Provider: ProviderIMAP}); got != ProviderIMAP {
		t.Fatalf("imap default=%q", got)
	}
	if got := AccountBadgeProvider(AccountConfig{
		Provider: ProviderIMAP, IconPreset: "bogus",
	}); got != ProviderIMAP {
		t.Fatalf("invalid preset fallback=%q", got)
	}
	for _, id := range []ProviderType{"yahoo", "proton", "126", "exmail", "189"} {
		if got := AccountBadgeProvider(AccountConfig{Provider: ProviderIMAP, IconPreset: id}); got != id {
			t.Fatalf("preset %q badge=%q", id, got)
		}
	}
}

func TestIconPresetsHaveUniqueIDs(t *testing.T) {
	seen := map[ProviderType]bool{}
	for _, p := range IconPresets() {
		if p.ID == "" || p.Label == "" {
			t.Fatalf("incomplete preset: %+v", p)
		}
		if seen[p.ID] {
			t.Fatalf("duplicate preset id %q", p.ID)
		}
		seen[p.ID] = true
	}
}
