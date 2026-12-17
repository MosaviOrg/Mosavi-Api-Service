// Package channel is the outbound client of the channel service (Mosavi-Channel-Service) internal API.
// Used by the Mosavi-Api-Service thin proxy (/api/v1/me/channels, links/preview, search, search/channels) to fetch private channel data; data is passed through raw.
package channel

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/config"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/apicontext"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/util/constant"
)

const channelTimeout = 10 * time.Second

// Client is the outbound facade of the channel service internal API. An empty baseURL means not configured (calls return an error, handled by the front as a fallback).
type Client struct {
	baseURL    string
	httpClient *http.Client
}

func NewClient(cfg config.Env) *Client {
	return &Client{
		baseURL:    strings.TrimRight(strings.TrimSpace(cfg.ChannelService.BaseUrl), "/"),
		httpClient: &http.Client{Timeout: channelTimeout},
	}
}

// Envelope is the unified response envelope (code/msg/data) of the channel internal service; data is passed through as is (raw).
type Envelope struct {
	Code int             `json:"code"`
	Msg  string          `json:"msg"`
	Data json.RawMessage `json:"data"`
}

// get is a generic GET + envelope decoding.
// error = not configured / transport failure / non-200 / parse failure (the front maps it to the Mosavi-Api-Service upstream error code);
// *Envelope = the upstream response (including business code/msg/data, passed through by the front).
func (c *Client) get(ctx *apicontext.ApiContext, path string, query url.Values) (*Envelope, error) {
	if c.baseURL == "" {
		return nil, fmt.Errorf("channel service base url not configured")
	}
	fullURL := c.baseURL + path
	if len(query) > 0 {
		fullURL += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fullURL, nil)
	if err != nil {
		// *url.Error embeds the full URL including the query string (user ids / search keywords); keep only the cause.
		var uerr *url.Error
		if errors.As(err, &uerr) {
			err = uerr.Err
		}
		return nil, fmt.Errorf("channel internal %s: invalid request URL: %w", path, err)
	}
	// Cross-service tracing: pass the trace headers through so that the traceIds on the Mosavi-Api-Service and channel sides can be linked (S-1).
	req.Header.Set(constant.HeaderTraceID, ctx.GetTraceId())
	req.Header.Set(constant.HeaderRootTraceID, ctx.GetRootTraceId())

	resp, err := c.httpClient.Do(req)
	if err != nil {
		// *url.Error embeds the full URL including the query string (user ids / search keywords); keep only the cause.
		var uerr *url.Error
		if errors.As(err, &uerr) {
			err = uerr.Err
		}
		return nil, fmt.Errorf("channel internal %s: %w", path, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("channel internal %s: read response body: %w", path, err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("channel internal %s status %d", path, resp.StatusCode)
	}
	var env Envelope
	if err := json.Unmarshal(body, &env); err != nil {
		return nil, fmt.Errorf("channel internal %s: decode response (%d bytes): %w", path, len(body), err)
	}
	return &env, nil
}

// MyChannelList calls GET /internal/v1/me/channels.
func (c *Client) MyChannelList(ctx *apicontext.ApiContext, pubkey, since, page, pageSize string) (*Envelope, error) {
	q := url.Values{}
	q.Set("pubkey", pubkey)
	setIfNotEmpty(q, "since", since)
	setIfNotEmpty(q, "page", page)
	setIfNotEmpty(q, "pageSize", pageSize)
	return c.get(ctx, "/internal/v1/me/channels", q)
}

// PreviewByLinkCode calls GET /internal/v1/links/preview; it does not send pubkey (the endpoint needs none).
func (c *Client) PreviewByLinkCode(ctx *apicontext.ApiContext, linkCode string) (*Envelope, error) {
	q := url.Values{}
	q.Set("linkCode", linkCode)
	return c.get(ctx, "/internal/v1/links/preview", q)
}

// SearchChannels calls GET /internal/v1/search (first screen, page=1).
func (c *Client) SearchChannels(ctx *apicontext.ApiContext, pubkey, keyword, page, pageSize string) (*Envelope, error) {
	q := url.Values{}
	q.Set("pubkey", pubkey)
	q.Set("keyword", keyword)
	setIfNotEmpty(q, "page", page)
	setIfNotEmpty(q, "pageSize", pageSize)
	return c.get(ctx, "/internal/v1/search", q)
}

// SearchUnjoinedChannels calls GET /internal/v1/search/channels (continued loading, page>=2).
func (c *Client) SearchUnjoinedChannels(ctx *apicontext.ApiContext, pubkey, keyword, scope, page, pageSize string) (*Envelope, error) {
	q := url.Values{}
	q.Set("pubkey", pubkey)
	q.Set("keyword", keyword)
	setIfNotEmpty(q, "scope", scope)
	setIfNotEmpty(q, "page", page)
	setIfNotEmpty(q, "pageSize", pageSize)
	return c.get(ctx, "/internal/v1/search/channels", q)
}

func setIfNotEmpty(q url.Values, key, val string) {
	if val != "" {
		q.Set(key, val)
	}
}
