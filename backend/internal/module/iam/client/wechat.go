package client

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"halo-canvas/internal/module/iam/service"
	"halo-canvas/internal/shared/errs"
)

type WeChatOAuthClient struct {
	mu         sync.RWMutex
	apiBase    string
	httpClient *http.Client
}

var _ service.WeChatClient = (*WeChatOAuthClient)(nil)

func NewWeChatClient(apiBase ...string) *WeChatOAuthClient {
	base := "https://api.weixin.qq.com"
	if len(apiBase) > 0 && strings.TrimSpace(apiBase[0]) != "" {
		base = strings.TrimRight(strings.TrimSpace(apiBase[0]), "/")
	}
	return &WeChatOAuthClient{
		apiBase:    base,
		httpClient: &http.Client{Timeout: 10 * time.Second},
	}
}

func (c *WeChatOAuthClient) SetBaseURL(baseURL string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/"); trimmed != "" {
		c.apiBase = trimmed
	}
}

func (c *WeChatOAuthClient) ExchangeCode(ctx context.Context, appID, appSecret, code string) (*service.WeChatIdentity, error) {
	c.mu.RLock()
	base := c.apiBase
	c.mu.RUnlock()

	tokenURL := fmt.Sprintf(
		"%s/sns/oauth2/access_token?appid=%s&secret=%s&code=%s&grant_type=authorization_code",
		base,
		url.QueryEscape(appID),
		url.QueryEscape(appSecret),
		url.QueryEscape(code),
	)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, tokenURL, nil)
	if err != nil {
		return nil, errs.New(errs.CodeInternal, http.StatusBadGateway, nil)
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, errs.New(errs.CodeInternal, http.StatusBadGateway, nil)
	}
	defer resp.Body.Close()

	rawBody, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
	var wxTok struct {
		AccessToken string `json:"access_token"`
		OpenID      string `json:"openid"`
		UnionID     string `json:"unionid"`
		ErrCode     int    `json:"errcode"`
		ErrMsg      string `json:"errmsg"`
	}
	_ = json.Unmarshal(rawBody, &wxTok)
	if wxTok.ErrCode != 0 || strings.TrimSpace(wxTok.OpenID) == "" {
		return nil, errs.Unauthorized()
	}

	nickname := ""
	if wxTok.AccessToken != "" {
		infoURL := fmt.Sprintf(
			"%s/sns/userinfo?access_token=%s&openid=%s&lang=zh_CN",
			base,
			url.QueryEscape(wxTok.AccessToken),
			url.QueryEscape(wxTok.OpenID),
		)
		if infoReq, iErr := http.NewRequestWithContext(ctx, http.MethodGet, infoURL, nil); iErr == nil {
			if infoResp, doErr := c.httpClient.Do(infoReq); doErr == nil {
				b, _ := io.ReadAll(io.LimitReader(infoResp.Body, 4096))
				_ = infoResp.Body.Close()
				var info struct {
					Nickname string `json:"nickname"`
				}
				_ = json.Unmarshal(b, &info)
				nickname = strings.TrimSpace(info.Nickname)
			}
		}
	}

	return &service.WeChatIdentity{
		OpenID:   strings.TrimSpace(wxTok.OpenID),
		UnionID:  strings.TrimSpace(wxTok.UnionID),
		Nickname: nickname,
	}, nil
}
