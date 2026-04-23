package bots

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/freqtrade/hub/internal/platform/httpx"
)

const freqtradeRequestTimeout = 5 * time.Second

type FreqtradeClient struct {
	httpClient *http.Client
	baseURL    string
	sessions   *SessionStore
}

type tokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
}

type VersionResp struct {
	Version    string `json:"version"`
	APIVersion string `json:"api_version"`
}

type HealthResp struct {
	LastProcess string `json:"last_process"`
	BotName     string `json:"bot_name"`
}

type ShowConfigResp struct {
	RunMode  string `json:"runmode"`
	BotName  string `json:"bot_name"`
	Strategy string `json:"strategy"`
}

type TradeStatus struct {
	TradeID   int64   `json:"trade_id"`
	Pair      string  `json:"pair"`
	IsOpen    bool    `json:"is_open"`
	Amount    float64 `json:"amount"`
	OpenRate  float64 `json:"open_rate"`
	ProfitPct float64 `json:"profit_pct"`
}

type CountResp struct {
	Current    int `json:"current"`
	MaxOpen    int `json:"max_open_trades"`
	TotalStake int `json:"total_stake"`
}

type LockItem struct {
	Pair   string `json:"pair"`
	Reason string `json:"reason"`
}

type LocksResp struct {
	Locks []LockItem `json:"locks"`
}

type ProfitResp struct {
	ProfitAllCoin    float64 `json:"profit_all_coin"`
	ProfitAllPercent float64 `json:"profit_all_percent"`
	TradeCount       int     `json:"trade_count"`
}

type PairCandlesResp struct {
	Pair      string  `json:"pair"`
	Timeframe string  `json:"timeframe"`
	Candles   [][]any `json:"candles"`
}

func NewFreqtradeClient(baseURL string, sessions *SessionStore, httpClient *http.Client) *FreqtradeClient {
	if httpClient == nil {
		httpClient = &http.Client{}
	}
	return &FreqtradeClient{
		httpClient: httpClient,
		baseURL:    strings.TrimRight(baseURL, "/"),
		sessions:   sessions,
	}
}

func (c *FreqtradeClient) Login(ctx context.Context, username, password string) (access, refresh string, expiresAt time.Time, err error) {
	requestCtx, cancel := withTimeout(ctx)
	defer cancel()

	req, err := http.NewRequestWithContext(requestCtx, http.MethodPost, c.baseURL+"/api/v1/token/login", nil)
	if err != nil {
		return "", "", time.Time{}, err
	}
	req.SetBasicAuth(username, password)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", "", time.Time{}, err
	}
	defer resp.Body.Close()

	if err := mapStatusError(resp.StatusCode); err != nil {
		return "", "", time.Time{}, err
	}

	var response tokenResponse
	if err := json.NewDecoder(resp.Body).Decode(&response); err != nil {
		return "", "", time.Time{}, err
	}
	return response.AccessToken, response.RefreshToken, parseExpiry(response.AccessToken, time.Now().Add(10*time.Minute)), nil
}

func (c *FreqtradeClient) Refresh(ctx context.Context, refreshToken string) (access string, expiresAt time.Time, err error) {
	var response tokenResponse
	err = c.postJSON(ctx, "/api/v1/token/refresh", map[string]string{"refresh_token": refreshToken}, &response, "")
	if err != nil {
		return "", time.Time{}, err
	}
	return response.AccessToken, parseExpiry(response.AccessToken, time.Now().Add(10*time.Minute)), nil
}

func (c *FreqtradeClient) Version(ctx context.Context, botID uuid.UUID) (VersionResp, error) {
	var response VersionResp
	err := c.doGet(ctx, botID, "/api/v1/version", &response)
	return response, err
}

func (c *FreqtradeClient) Health(ctx context.Context, botID uuid.UUID) (HealthResp, error) {
	var response HealthResp
	err := c.doGet(ctx, botID, "/api/v1/health", &response)
	return response, err
}

func (c *FreqtradeClient) ShowConfig(ctx context.Context, botID uuid.UUID) (ShowConfigResp, error) {
	var response ShowConfigResp
	err := c.doGet(ctx, botID, "/api/v1/show_config", &response)
	return response, err
}

func (c *FreqtradeClient) ShowConfigMap(ctx context.Context, botID uuid.UUID) (map[string]any, error) {
	response := map[string]any{}
	err := c.doGet(ctx, botID, "/api/v1/show_config", &response)
	return response, err
}

func (c *FreqtradeClient) Status(ctx context.Context, botID uuid.UUID) ([]TradeStatus, error) {
	var response []TradeStatus
	err := c.doGet(ctx, botID, "/api/v1/status", &response)
	return response, err
}

func (c *FreqtradeClient) Count(ctx context.Context, botID uuid.UUID) (CountResp, error) {
	var response CountResp
	err := c.doGet(ctx, botID, "/api/v1/count", &response)
	return response, err
}

func (c *FreqtradeClient) Locks(ctx context.Context, botID uuid.UUID) (LocksResp, error) {
	var response LocksResp
	err := c.doGet(ctx, botID, "/api/v1/locks", &response)
	return response, err
}

func (c *FreqtradeClient) Profit(ctx context.Context, botID uuid.UUID) (ProfitResp, error) {
	var response ProfitResp
	err := c.doGet(ctx, botID, "/api/v1/profit", &response)
	return response, err
}

func (c *FreqtradeClient) PairCandles(ctx context.Context, botID uuid.UUID, pair, timeframe string, limit int) (PairCandlesResp, error) {
	query := url.Values{}
	query.Set("pair", pair)
	query.Set("timeframe", timeframe)
	if limit > 0 {
		query.Set("limit", strconv.Itoa(limit))
	}
	var response PairCandlesResp
	err := c.doGet(ctx, botID, "/api/v1/pair_candles?"+query.Encode(), &response)
	return response, err
}

func (c *FreqtradeClient) Start(ctx context.Context, botID uuid.UUID) error {
	return c.doPost(ctx, botID, "/api/v1/start", nil, nil)
}

func (c *FreqtradeClient) Stop(ctx context.Context, botID uuid.UUID) error {
	return c.doPost(ctx, botID, "/api/v1/stop", nil, nil)
}

func (c *FreqtradeClient) StopBuy(ctx context.Context, botID uuid.UUID) error {
	return c.doPost(ctx, botID, "/api/v1/stopbuy", nil, nil)
}

func (c *FreqtradeClient) ReloadConfig(ctx context.Context, botID uuid.UUID) error {
	return c.doPost(ctx, botID, "/api/v1/reload_config", nil, nil)
}

func (c *FreqtradeClient) doGet(ctx context.Context, botID uuid.UUID, path string, out any) error {
	token, err := c.accessToken(ctx, botID)
	if err != nil {
		return err
	}
	requestCtx, cancel := withTimeout(ctx)
	defer cancel()

	req, err := http.NewRequestWithContext(requestCtx, http.MethodGet, c.baseURL+path, nil)
	if err != nil {
		return err
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if err := mapStatusError(resp.StatusCode); err != nil {
		return err
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func (c *FreqtradeClient) doPost(ctx context.Context, botID uuid.UUID, path string, body, out any) error {
	token, err := c.accessToken(ctx, botID)
	if err != nil {
		return err
	}
	return c.postJSON(ctx, path, body, out, token)
}

func (c *FreqtradeClient) postJSON(ctx context.Context, path string, body, out any, bearer string) error {
	requestCtx, cancel := withTimeout(ctx)
	defer cancel()

	var payload bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&payload).Encode(body); err != nil {
			return err
		}
	}

	req, err := http.NewRequestWithContext(requestCtx, http.MethodPost, c.baseURL+path, &payload)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if err := mapStatusError(resp.StatusCode); err != nil {
		return err
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func (c *FreqtradeClient) accessToken(ctx context.Context, botID uuid.UUID) (string, error) {
	if c.sessions == nil {
		return "", &httpx.APIError{Status: 502, Code: "BOT_AUTH_EXPIRED", Message: "bot auth expired"}
	}
	session, err := c.sessions.Get(ctx, botID)
	if err != nil {
		return "", err
	}
	return session.AccessToken, nil
}

func withTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, freqtradeRequestTimeout)
}

func mapStatusError(status int) error {
	if status >= 200 && status < 300 {
		return nil
	}
	if status == http.StatusUnauthorized {
		return &httpx.APIError{Status: http.StatusUnauthorized, Code: "BOT_AUTH_EXPIRED", Message: "bot auth expired"}
	}
	return &httpx.APIError{Status: http.StatusBadGateway, Code: "UPSTREAM_ERROR", Message: "upstream request failed", Details: map[string]any{"upstream_status": status}}
}

func parseExpiry(tokenString string, fallback time.Time) time.Time {
	claims := jwt.MapClaims{}
	if _, _, err := jwt.NewParser(jwt.WithoutClaimsValidation()).ParseUnverified(tokenString, claims); err != nil {
		return fallback
	}
	exp, ok := claims["exp"]
	if !ok {
		return fallback
	}
	switch value := exp.(type) {
	case float64:
		return time.Unix(int64(value), 0)
	case json.Number:
		parsed, err := value.Int64()
		if err != nil {
			return fallback
		}
		return time.Unix(parsed, 0)
	default:
		return fallback
	}
}
