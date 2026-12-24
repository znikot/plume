package mail

import (
	"context"
	"encoding/base64"
	"strings"
	"testing"
	"time"
)

func TestXOAUTH2InitialResponse(t *testing.T) {
	raw := buildXOAuth2InitialResponse("user@example.com", "tok")
	want := "user=user@example.com\x01auth=Bearer tok\x01\x01"
	if string(raw) != want {
		t.Fatalf("payload mismatch: %q", raw)
	}
	enc := base64.StdEncoding.EncodeToString(raw)
	if enc == "" {
		t.Fatal("expected base64")
	}
}

func TestUsesOAuthAuth(t *testing.T) {
	cfg := AccountConfig{Provider: ProviderOutlook}
	if !UsesOAuthAuth(cfg, AccountSecrets{}) {
		t.Fatal("outlook should require oauth")
	}
	cfg = AccountConfig{Provider: ProviderGmail, AuthMethod: AuthPassword}
	if UsesOAuthAuth(cfg, AccountSecrets{RefreshToken: "rt"}) {
		t.Fatal("explicit password should win")
	}
	cfg = AccountConfig{Provider: ProviderGmail}
	if !UsesOAuthAuth(cfg, AccountSecrets{RefreshToken: "rt"}) {
		t.Fatal("gmail with refresh token should use oauth")
	}
}

func TestParseOAuthCallbackQuery(t *testing.T) {
	code, state, errMsg, err := ParseOAuthCallbackQuery("http://127.0.0.1:1/oauth/callback?code=abc&state=xyz")
	if err != nil || code != "abc" || state != "xyz" || errMsg != "" {
		t.Fatalf("unexpected parse: %q %q %q %v", code, state, errMsg, err)
	}
	_, _, errMsg, err = ParseOAuthCallbackQuery("http://127.0.0.1/oauth/callback?error=access_denied&state=s")
	if err != nil || errMsg != "access_denied" {
		t.Fatalf("expected error param, got %q %v", errMsg, err)
	}
}

func TestRunOAuthLoginCancelsPromptly(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 800*time.Millisecond)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := RunOAuthLogin(ctx, ProviderGmail, OAuthClientConfig{ClientID: "test-client"}, OAuthLoginOptions{
			OpenURL: func(string) error { return nil },
		})
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("expected cancel error")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("RunOAuthLogin did not return after context cancel")
	}
}

func TestPKCEChallenge(t *testing.T) {
	v := "test-verifier-value"
	ch := pkceChallenge(v)
	if ch == "" || strings.Contains(ch, "+") || strings.Contains(ch, "/") {
		t.Fatalf("invalid challenge: %q", ch)
	}
	if pkceChallenge(v) != ch {
		t.Fatal("challenge should be deterministic")
	}
}