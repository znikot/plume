package mail

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"net"
	"net/http"
	"net/smtp"
	"net/url"
	"strings"
	"time"

	"github.com/emersion/go-sasl"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
)

const oauthLoopbackPath = "/oauth/callback"

// OAuthClientConfig 描述 OAuth 2.0 桌面客户端凭据（由用户或环境变量提供）。
type OAuthClientConfig struct {
	ClientID     string
	ClientSecret string
	// OAuthTenant 微软登录 tenants 段，空则 common。
	OAuthTenant string
}

// OAuthLoginOptions 控制浏览器授权流程。
type OAuthLoginOptions struct {
	LoginHint string
	OpenURL   func(url string) error
}

func oauthScopes(provider ProviderType) ([]string, error) {
	switch provider {
	case ProviderGmail:
		return []string{"https://mail.google.com/"}, nil
	case ProviderOutlook:
		return []string{
			"https://outlook.office.com/IMAP.AccessAsUser.All",
			"https://outlook.office.com/SMTP.Send",
			"offline_access",
		}, nil
	default:
		return nil, fmt.Errorf("不支持 OAuth 的服务商: %s", provider)
	}
}

func oauthEndpoint(provider ProviderType, msTenant string) (oauth2.Endpoint, error) {
	switch provider {
	case ProviderGmail:
		return google.Endpoint, nil
	case ProviderOutlook:
		tenant := normalizeMicrosoftOAuthTenant(msTenant)
		base := "https://login.microsoftonline.com/" + tenant + "/oauth2/v2.0"
		return oauth2.Endpoint{
			AuthURL:  base + "/authorize",
			TokenURL: base + "/token",
		}, nil
	default:
		return oauth2.Endpoint{}, fmt.Errorf("不支持 OAuth 的服务商: %s", provider)
	}
}

func oauthConfig(provider ProviderType, client OAuthClientConfig, redirectURL string) (oauth2.Config, error) {
	if strings.TrimSpace(client.ClientID) == "" {
		return oauth2.Config{}, errors.New("未配置 OAuth Client ID：请在数据目录放置 oauth 凭据文件，或设置环境变量（Gmail: PLUME_GMAIL_CLIENT_ID；Outlook: PLUME_OUTLOOK_CLIENT_ID）")
	}
	scopes, err := oauthScopes(provider)
	if err != nil {
		return oauth2.Config{}, err
	}
	endpoint, err := oauthEndpoint(provider, client.OAuthTenant)
	if err != nil {
		return oauth2.Config{}, err
	}
	return oauth2.Config{
		ClientID:     strings.TrimSpace(client.ClientID),
		ClientSecret: strings.TrimSpace(client.ClientSecret),
		RedirectURL:  redirectURL,
		Scopes:       scopes,
		Endpoint:     endpoint,
	}, nil
}

// RunOAuthLogin 在本机回环地址完成 OAuth 2.0 PKCE 授权，并返回待加密的账号凭据。
func RunOAuthLogin(ctx context.Context, provider ProviderType, client OAuthClientConfig, opts OAuthLoginOptions) (AccountSecrets, error) {
	if opts.OpenURL == nil {
		return AccountSecrets{}, errors.New("缺少打开浏览器的回调")
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return AccountSecrets{}, fmt.Errorf("启动本地 OAuth 回调服务失败: %w", err)
	}
	defer ln.Close()

	port := ln.Addr().(*net.TCPAddr).Port
	redirectURL := fmt.Sprintf("http://127.0.0.1:%d%s", port, oauthLoopbackPath)
	conf, err := oauthConfig(provider, client, redirectURL)
	if err != nil {
		return AccountSecrets{}, err
	}

	verifier, err := generatePKCEVerifier()
	if err != nil {
		return AccountSecrets{}, err
	}
	state, err := randomURLSafe(24)
	if err != nil {
		return AccountSecrets{}, err
	}

	authOpts := []oauth2.AuthCodeOption{
		oauth2.SetAuthURLParam("code_challenge", pkceChallenge(verifier)),
		oauth2.SetAuthURLParam("code_challenge_method", "S256"),
	}
	if hint := strings.TrimSpace(opts.LoginHint); hint != "" {
		authOpts = append(authOpts, oauth2.SetAuthURLParam("login_hint", hint))
	}
	authURL := conf.AuthCodeURL(state, authOpts...)

	codeCh := make(chan string, 1)
	errCh := make(chan error, 1)
	mux := http.NewServeMux()
	srv := &http.Server{Handler: mux}
	mux.HandleFunc(oauthLoopbackPath, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("state") != state {
			errCh <- errors.New("OAuth state 校验失败")
			_, _ = io.WriteString(w, oauthResultHTML("授权失败", "状态校验失败，请关闭此页并在应用中重试。"))
			return
		}
		if msg := r.URL.Query().Get("error"); msg != "" {
			desc := r.URL.Query().Get("error_description")
			if desc != "" {
				msg = msg + ": " + desc
			}
			errCh <- errors.New(msg)
			_, _ = io.WriteString(w, oauthResultHTML("授权失败", "请关闭此页并返回 Plume 重试。"))
			return
		}
		code := r.URL.Query().Get("code")
		if code == "" {
			errCh <- errors.New("未收到授权码")
			_, _ = io.WriteString(w, oauthResultHTML("授权失败", "未收到授权码。"))
			return
		}
		_, _ = io.WriteString(w, oauthResultHTML("授权成功", "可以关闭此页并返回 Plume。"))
		codeCh <- code
	})

	go func() {
		if serveErr := srv.Serve(ln); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			select {
			case errCh <- serveErr:
			default:
			}
		}
	}()
	stopSrv := make(chan struct{})
	defer close(stopSrv)
	go func() {
		select {
		case <-ctx.Done():
			_ = srv.Close()
		case <-stopSrv:
		}
	}()
	defer func() { _ = srv.Close() }()

	if err := opts.OpenURL(authURL); err != nil {
		return AccountSecrets{}, fmt.Errorf("无法打开浏览器: %w", err)
	}

	var code string
	select {
	case <-ctx.Done():
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return AccountSecrets{}, errors.New("OAuth 授权超时：请重试并在浏览器中完成登录，或点击取消")
		}
		return AccountSecrets{}, errors.New("OAuth 授权已取消")
	case err := <-errCh:
		return AccountSecrets{}, err
	case code = <-codeCh:
	}

	tok, err := conf.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		return AccountSecrets{}, fmt.Errorf("兑换访问令牌失败: %w", err)
	}
	sec := tokenToSecrets(tok)
	sec.ClientID = conf.ClientID
	sec.ClientSecret = conf.ClientSecret
	sec.OAuthTenant = strings.TrimSpace(client.OAuthTenant)
	return sec, nil
}

func tokenToSecrets(tok *oauth2.Token) AccountSecrets {
	sec := AccountSecrets{
		AccessToken: tok.AccessToken,
	}
	if rt := tok.RefreshToken; rt != "" {
		sec.RefreshToken = rt
	}
	if !tok.Expiry.IsZero() {
		sec.TokenExpiry = tok.Expiry
	}
	if extra, ok := tok.Extra("refresh_token").(string); ok && sec.RefreshToken == "" {
		sec.RefreshToken = extra
	}
	return sec
}

// RefreshOAuthToken 使用 refresh_token 续期访问令牌。
func normalizeMicrosoftOAuthTenant(tenant string) string {
	t := strings.TrimSpace(strings.ToLower(tenant))
	if t == "" {
		if env := strings.TrimSpace(strings.ToLower(os.Getenv("PLUME_OUTLOOK_OAUTH_TENANT"))); env != "" {
			t = env
		}
	}
	switch t {
	case "", "common":
		return "common"
	case "consumers", "consumer", "personal":
		return "consumers"
	case "organizations", "orgs", "work":
		return "organizations"
	default:
		// 允许直接填写租户 ID GUID。
		return tenant
	}
}

func RefreshOAuthToken(ctx context.Context, provider ProviderType, sec AccountSecrets) (AccountSecrets, error) {
	if strings.TrimSpace(sec.RefreshToken) == "" {
		return AccountSecrets{}, errors.New("OAuth 刷新令牌缺失，请重新登录")
	}
	endpoint, err := oauthEndpoint(provider, sec.OAuthTenant)
	if err != nil {
		return AccountSecrets{}, err
	}
	conf := &oauth2.Config{
		ClientID:     strings.TrimSpace(sec.ClientID),
		ClientSecret: strings.TrimSpace(sec.ClientSecret),
		Endpoint:     endpoint,
	}
	src := conf.TokenSource(ctx, &oauth2.Token{
		AccessToken:  sec.AccessToken,
		RefreshToken: sec.RefreshToken,
		Expiry:       sec.TokenExpiry,
	})
	tok, err := src.Token()
	if err != nil {
		return AccountSecrets{}, fmt.Errorf("刷新 OAuth 令牌失败: %w", err)
	}
	out := sec
	out.AccessToken = tok.AccessToken
	if rt := tok.RefreshToken; rt != "" {
		out.RefreshToken = rt
	}
	if !tok.Expiry.IsZero() {
		out.TokenExpiry = tok.Expiry
	}
	return out, nil
}

func ensureFreshAccessToken(ctx context.Context, provider ProviderType, sec *AccountSecrets) (string, error) {
	if strings.TrimSpace(sec.AccessToken) != "" && time.Until(sec.TokenExpiry) > 90*time.Second {
		return sec.AccessToken, nil
	}
	refreshed, err := RefreshOAuthToken(ctx, provider, *sec)
	if err != nil {
		return "", err
	}
	*sec = refreshed
	return sec.AccessToken, nil
}

// xoauth2SASLClient 实现 Gmail / Outlook 的 IMAP XOAUTH2 机制。
type xoauth2SASLClient struct {
	username string
	token    string
}

func newXOAUTH2Client(username, accessToken string) sasl.Client {
	return &xoauth2SASLClient{username: username, token: accessToken}
}

func xoauth2InitialResponse(username, accessToken string) []byte {
	payload := "user=" + username + "\x01auth=Bearer " + accessToken + "\x01\x01"
	return []byte(payload)
}

func (c *xoauth2SASLClient) Start() (mech string, ir []byte, err error) {
	if strings.TrimSpace(c.username) == "" || strings.TrimSpace(c.token) == "" {
		return "", nil, errors.New("XOAUTH2: 缺少用户名或访问令牌")
	}
	resp := xoauth2InitialResponse(c.username, c.token)
	return "XOAUTH2", resp, nil
}

func (c *xoauth2SASLClient) Next(_ []byte) ([]byte, error) {
	return nil, errors.New("XOAUTH2: 意外的服务器质询")
}

// smtpXOAUTH2 供 net/smtp 使用的 XOAUTH2 认证。
type smtpXOAUTH2 struct {
	host, user, token string
}

func (a smtpXOAUTH2) Start(server *smtp.ServerInfo) (string, []byte, error) {
	if server.Name != a.host {
		return "", nil, errors.New("SMTP 服务器主机不匹配")
	}
	return "XOAUTH2", xoauth2InitialResponse(a.user, a.token), nil
}

func (smtpXOAUTH2) Next(_ []byte, more bool) ([]byte, error) {
	if more {
		return nil, errors.New("SMTP XOAUTH2 认证响应异常")
	}
	return nil, nil
}

func generatePKCEVerifier() (string, error) {
	return randomURLSafe(32)
}

func pkceChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func randomURLSafe(n int) (string, error) {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func oauthResultHTML(title, body string) string {
	title = escapeHTML(title)
	body = escapeHTML(body)
	return fmt.Sprintf(`<!DOCTYPE html><html lang="zh-CN"><head><meta charset="utf-8"><title>%s</title>
<style>body{font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",sans-serif;padding:2.5rem;color:#111;background:#f8fafc;}
.card{max-width:32rem;margin:auto;background:#fff;border-radius:12px;padding:2rem;box-shadow:0 8px 30px rgba(15,23,42,.08);}</style>
</head><body><div class="card"><h1>%s</h1><p>%s</p></div></body></html>`, title, title, body)
}

func escapeHTML(s string) string {
	repl := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")
	return repl.Replace(s)
}

// ParseOAuthCallbackQuery 解析授权回调 URL 查询参数，便于单测。
func ParseOAuthCallbackQuery(raw string) (code, state, errMsg string, err error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", "", "", err
	}
	q := u.Query()
	if e := q.Get("error"); e != "" {
		return "", q.Get("state"), e, nil
	}
	return q.Get("code"), q.Get("state"), "", nil
}