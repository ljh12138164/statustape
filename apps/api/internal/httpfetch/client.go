package httpfetch

import (
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	DefaultMaxBytes   = 2 * 1024 * 1024 // 2 MiB hard response cap
	DefaultTimeout    = 15 * time.Second
	DefaultRetryDelay = 1200 * time.Millisecond
	UserAgent         = "StatusTapeRadar/1.0 (+https://status.ljhboard.cn; read-only public status)"
)

type RelayConfig struct {
	CFRelayURL    string
	CFRelaySecret string
	ForceIPv4     bool
}

type Client struct {
	httpClient *http.Client
	relay      RelayConfig
	maxBytes   int64
	retryDelay time.Duration
}

type Response struct {
	StatusCode  int
	Body        []byte
	ContentType string
	ViaRelay    string
}

func New(relay RelayConfig) *Client {
	dialer := &net.Dialer{Timeout: 8 * time.Second, KeepAlive: 30 * time.Second}
	dialCtx := dialer.DialContext
	if relay.ForceIPv4 {
		dialCtx = func(ctx context.Context, _, addr string) (net.Conn, error) {
			return dialer.DialContext(ctx, "tcp4", addr)
		}
	}
	transport := &http.Transport{
		DialContext:           dialCtx,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          8,
		MaxIdleConnsPerHost:   2,
		IdleConnTimeout:       45 * time.Second,
		TLSHandshakeTimeout:   8 * time.Second,
		ResponseHeaderTimeout: DefaultTimeout,
		DisableCompression:    false,
	}
	return &Client{
		httpClient: &http.Client{
			Timeout:   DefaultTimeout,
			Transport: transport,
		},
		relay:      relay,
		maxBytes:   DefaultMaxBytes,
		retryDelay: DefaultRetryDelay,
	}
}

func NewWithHTTPClient(hc *http.Client, relay RelayConfig) *Client {
	return &Client{
		httpClient: hc,
		relay:      relay,
		maxBytes:   DefaultMaxBytes,
		retryDelay: 0,
	}
}

func (c *Client) relayTarget(rawURL string) (string, string) {
	sep := "?"
	if strings.Contains(c.relay.CFRelayURL, "?") {
		sep = "&"
	}
	return c.relay.CFRelayURL + sep + "target=" + url.QueryEscape(rawURL), c.relay.CFRelaySecret
}

func (c *Client) Get(ctx context.Context, rawURL, relayMode string) (*Response, error) {
	if strings.EqualFold(strings.TrimSpace(relayMode), "cf_worker") && c.relay.CFRelayURL != "" {
		targetURL, secret := c.relayTarget(rawURL)
		return c.doGet(ctx, targetURL, rawURL, "cf_worker", secret, 2)
	}

	resp, err := c.doGet(ctx, rawURL, rawURL, "direct", "", 2)
	if err == nil {
		return resp, nil
	}
	// Fall back to Cloudflare relay once on direct network/timeout failure when configured.
	if c.relay.CFRelayURL != "" && ctx.Err() == nil {
		targetURL, secret := c.relayTarget(rawURL)
		if fbResp, fbErr := c.doGet(ctx, targetURL, rawURL, "cf_worker_fallback", secret, 1); fbErr == nil && fbResp.StatusCode >= 200 && fbResp.StatusCode < 400 {
			return fbResp, nil
		}
	}
	return nil, err
}

func (c *Client) doGet(ctx context.Context, targetURL, rawURL, via, secret string, maxAttempts int) (*Response, error) {
	var resp *http.Response
	var err error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		req, reqErr := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
		if reqErr != nil {
			return nil, fmt.Errorf("build request: %w", reqErr)
		}
		req.Header.Set("User-Agent", UserAgent)
		req.Header.Set("Accept", "application/json, application/rss+xml, application/xml, text/xml, */*")
		req.Header.Set("Accept-Encoding", "gzip")
		if secret != "" {
			req.Header.Set("X-Relay-Secret", secret)
		}

		resp, err = c.httpClient.Do(req)
		if err == nil {
			break
		}
		if attempt == maxAttempts || ctx.Err() != nil {
			return nil, fmt.Errorf("http GET %s (%s): %w", rawURL, via, err)
		}
		if c.retryDelay > 0 {
			select {
			case <-ctx.Done():
				return nil, fmt.Errorf("http GET %s (%s): %w", rawURL, via, ctx.Err())
			case <-time.After(c.retryDelay):
			}
		}
	}
	defer resp.Body.Close()

	var stream io.Reader = io.LimitReader(resp.Body, c.maxBytes+1)
	if strings.EqualFold(resp.Header.Get("Content-Encoding"), "gzip") {
		gz, gzErr := gzip.NewReader(stream)
		if gzErr == nil {
			defer gz.Close()
			stream = io.LimitReader(gz, c.maxBytes+1)
		}
	}

	data, err := io.ReadAll(stream)
	if err != nil {
		return nil, fmt.Errorf("read body %s: %w", rawURL, err)
	}
	if int64(len(data)) > c.maxBytes {
		return nil, fmt.Errorf("response exceeds %d byte cap: %s", c.maxBytes, rawURL)
	}

	return &Response{
		StatusCode:  resp.StatusCode,
		Body:        data,
		ContentType: resp.Header.Get("Content-Type"),
		ViaRelay:    via,
	}, nil
}
