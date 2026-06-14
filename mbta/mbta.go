// Package mbta is the library behind the mbta command line:
// the HTTP client, request shaping, and the typed data models for the
// Massachusetts Bay Transportation Authority public API (api-v3.mbta.com).
//
// The free API requires no key. The Client sets a polite User-Agent, paces
// requests, and retries transient failures (429 and 5xx) with a capped backoff.
package mbta

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	neturl "net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Host is the MBTA API host.
const Host = "api-v3.mbta.com"

// Config holds all tunable parameters for the Client.
type Config struct {
	BaseURL   string
	UserAgent string
	Rate      time.Duration
	Timeout   time.Duration
	Retries   int
}

// DefaultConfig returns sensible defaults for the MBTA API.
func DefaultConfig() Config {
	return Config{
		BaseURL:   "https://api-v3.mbta.com",
		UserAgent: "Mozilla/5.0 (compatible; mbta-cli/dev; +https://github.com/tamnd/mbta-cli)",
		Rate:      500 * time.Millisecond,
		Timeout:   15 * time.Second,
		Retries:   3,
	}
}

// Client talks to the MBTA API over HTTP.
type Client struct {
	cfg  Config
	http *http.Client
	mu   sync.Mutex
	last time.Time
}

// NewClient returns a Client configured with cfg.
func NewClient(cfg Config) *Client {
	return &Client{
		cfg:  cfg,
		http: &http.Client{Timeout: cfg.Timeout},
	}
}

// --- JSON:API wire types ---

type wireAttr = json.RawMessage

type wireResource struct {
	ID            string          `json:"id"`
	Type          string          `json:"type"`
	Attributes    json.RawMessage `json:"attributes"`
	Relationships json.RawMessage `json:"relationships"`
}

type wireResp struct {
	Data     []wireResource `json:"data"`
	Included []wireResource `json:"included"`
}

// routeTypeName maps the integer route type to a human-readable label.
func routeTypeName(t int) string {
	switch t {
	case 0:
		return "Light Rail"
	case 1:
		return "Subway"
	case 2:
		return "Commuter Rail"
	case 3:
		return "Bus"
	case 4:
		return "Ferry"
	default:
		return strconv.Itoa(t)
	}
}

// Routes returns subway/light rail routes. routeTypes is a comma-separated
// list like "0,1" (0=Light Rail, 1=Subway). Empty means all types.
func (c *Client) Routes(ctx context.Context, routeTypes string) ([]Route, error) {
	q := neturl.Values{}
	q.Set("fields[route]", "long_name,color,type,description")
	if routeTypes != "" {
		q.Set("filter[type]", routeTypes)
	}
	u := c.cfg.BaseURL + "/routes?" + q.Encode()
	body, err := c.get(ctx, u)
	if err != nil {
		return nil, err
	}
	var resp wireResp
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("decode routes: %w", err)
	}
	routes := make([]Route, 0, len(resp.Data))
	for _, r := range resp.Data {
		var attr struct {
			Name  string `json:"long_name"`
			Color string `json:"color"`
			Type  int    `json:"type"`
		}
		if err := json.Unmarshal(r.Attributes, &attr); err != nil {
			continue
		}
		routes = append(routes, Route{
			ID:       r.ID,
			Name:     attr.Name,
			Color:    attr.Color,
			Type:     attr.Type,
			TypeName: routeTypeName(attr.Type),
		})
	}
	return routes, nil
}

// Stops returns stops on a route.
func (c *Client) Stops(ctx context.Context, routeID string, limit int) ([]Stop, error) {
	q := neturl.Values{}
	q.Set("filter[route]", routeID)
	q.Set("fields[stop]", "name,municipality,latitude,longitude")
	u := c.cfg.BaseURL + "/stops?" + q.Encode()
	body, err := c.get(ctx, u)
	if err != nil {
		return nil, err
	}
	var resp wireResp
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("decode stops: %w", err)
	}
	stops := make([]Stop, 0, len(resp.Data))
	for _, r := range resp.Data {
		var attr struct {
			Name         string  `json:"name"`
			Municipality string  `json:"municipality"`
			Latitude     float64 `json:"latitude"`
			Longitude    float64 `json:"longitude"`
		}
		if err := json.Unmarshal(r.Attributes, &attr); err != nil {
			continue
		}
		stops = append(stops, Stop{
			ID:           r.ID,
			Name:         attr.Name,
			Municipality: attr.Municipality,
			Latitude:     attr.Latitude,
			Longitude:    attr.Longitude,
		})
		if limit > 0 && len(stops) >= limit {
			break
		}
	}
	return stops, nil
}

// Predictions returns arrival/departure predictions for a route.
// It resolves stop names from the included resources.
func (c *Client) Predictions(ctx context.Context, routeID string, limit int) ([]Prediction, error) {
	if limit <= 0 {
		limit = 20
	}
	q := neturl.Values{}
	q.Set("filter[route]", routeID)
	q.Set("page[limit]", strconv.Itoa(limit))
	q.Set("fields[prediction]", "departure_time,status,direction_id")
	q.Set("include", "stop")
	u := c.cfg.BaseURL + "/predictions?" + q.Encode()
	body, err := c.get(ctx, u)
	if err != nil {
		return nil, err
	}
	var resp wireResp
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("decode predictions: %w", err)
	}

	// Build a stop name index from included resources.
	stopNames := map[string]string{}
	for _, inc := range resp.Included {
		if inc.Type == "stop" {
			var attr struct {
				Name string `json:"name"`
			}
			if err := json.Unmarshal(inc.Attributes, &attr); err == nil {
				stopNames[inc.ID] = attr.Name
			}
		}
	}

	preds := make([]Prediction, 0, len(resp.Data))
	for _, r := range resp.Data {
		var attr struct {
			DepartureTime string `json:"departure_time"`
			Status        string `json:"status"`
			DirectionID   int    `json:"direction_id"`
		}
		if err := json.Unmarshal(r.Attributes, &attr); err != nil {
			continue
		}
		// Extract stop id from relationships.
		stopID := relStopID(r.Relationships)
		pred := Prediction{
			ID:            r.ID,
			DepartureTime: attr.DepartureTime,
			Status:        attr.Status,
			DirectionID:   attr.DirectionID,
			StopName:      stopNames[stopID],
		}
		preds = append(preds, pred)
	}
	return preds, nil
}

// relStopID extracts relationships.stop.data.id from a raw JSON relationships block.
func relStopID(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var rels struct {
		Stop struct {
			Data struct {
				ID string `json:"id"`
			} `json:"data"`
		} `json:"stop"`
	}
	if err := json.Unmarshal(raw, &rels); err != nil {
		return ""
	}
	return rels.Stop.Data.ID
}

// Vehicles returns live vehicle positions for a route.
func (c *Client) Vehicles(ctx context.Context, routeID string, limit int) ([]Vehicle, error) {
	q := neturl.Values{}
	q.Set("filter[route]", routeID)
	q.Set("fields[vehicle]", "label,current_status,latitude,longitude,speed")
	u := c.cfg.BaseURL + "/vehicles?" + q.Encode()
	body, err := c.get(ctx, u)
	if err != nil {
		return nil, err
	}
	var resp wireResp
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("decode vehicles: %w", err)
	}
	vehicles := make([]Vehicle, 0, len(resp.Data))
	for _, r := range resp.Data {
		var attr struct {
			Label     string  `json:"label"`
			Status    string  `json:"current_status"`
			Latitude  float64 `json:"latitude"`
			Longitude float64 `json:"longitude"`
			Speed     float64 `json:"speed"`
		}
		if err := json.Unmarshal(r.Attributes, &attr); err != nil {
			continue
		}
		vehicles = append(vehicles, Vehicle{
			ID:        r.ID,
			Label:     attr.Label,
			Status:    attr.Status,
			Latitude:  attr.Latitude,
			Longitude: attr.Longitude,
			Speed:     attr.Speed,
		})
		if limit > 0 && len(vehicles) >= limit {
			break
		}
	}
	return vehicles, nil
}

// Alerts returns service alerts for a route.
func (c *Client) Alerts(ctx context.Context, routeID string, limit int) ([]Alert, error) {
	q := neturl.Values{}
	if routeID != "" {
		q.Set("filter[route]", routeID)
	}
	q.Set("fields[alert]", "header,description,effect,lifecycle,severity_level")
	u := c.cfg.BaseURL + "/alerts?" + q.Encode()
	body, err := c.get(ctx, u)
	if err != nil {
		return nil, err
	}
	var resp wireResp
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("decode alerts: %w", err)
	}
	alerts := make([]Alert, 0, len(resp.Data))
	for _, r := range resp.Data {
		var attr struct {
			Header      string `json:"header"`
			Description string `json:"description"`
			Effect      string `json:"effect"`
			Lifecycle   string `json:"lifecycle"`
			Severity    int    `json:"severity_level"`
		}
		if err := json.Unmarshal(r.Attributes, &attr); err != nil {
			continue
		}
		alerts = append(alerts, Alert{
			ID:          r.ID,
			Header:      attr.Header,
			Description: attr.Description,
			Effect:      attr.Effect,
			Lifecycle:   attr.Lifecycle,
			Severity:    attr.Severity,
		})
		if limit > 0 && len(alerts) >= limit {
			break
		}
	}
	return alerts, nil
}

func (c *Client) get(ctx context.Context, url string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt <= c.cfg.Retries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff(attempt)):
			}
		}
		body, retry, err := c.do(ctx, url)
		if err == nil {
			return body, nil
		}
		lastErr = err
		if !retry {
			return nil, err
		}
	}
	return nil, fmt.Errorf("get %s: %w", url, lastErr)
}

func (c *Client) do(ctx context.Context, rawURL string) ([]byte, bool, error) {
	c.pace()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("User-Agent", c.cfg.UserAgent)
	req.Header.Set("Accept", "application/vnd.api+json")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, true, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		return nil, true, fmt.Errorf("http %d", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, false, fmt.Errorf("http %d", resp.StatusCode)
	}
	b, err := io.ReadAll(resp.Body)
	return b, err != nil, err
}

func (c *Client) pace() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cfg.Rate <= 0 {
		return
	}
	if wait := c.cfg.Rate - time.Since(c.last); wait > 0 {
		time.Sleep(wait)
	}
	c.last = time.Now()
}

func backoff(attempt int) time.Duration {
	return min(time.Duration(attempt)*500*time.Millisecond, 5*time.Second)
}

// --- record types ---

// Route is one transit route.
type Route struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Color    string `json:"color,omitempty"`
	Type     int    `json:"type"`
	TypeName string `json:"type_name,omitempty"`
}

// Stop is one stop or station on a route.
type Stop struct {
	ID           string  `json:"id"`
	Name         string  `json:"name"`
	Municipality string  `json:"municipality,omitempty"`
	Latitude     float64 `json:"latitude,omitempty"`
	Longitude    float64 `json:"longitude,omitempty"`
}

// Prediction is one arrival/departure prediction.
type Prediction struct {
	ID            string `json:"id"`
	DepartureTime string `json:"departure_time,omitempty"`
	Status        string `json:"status,omitempty"`
	DirectionID   int    `json:"direction_id"`
	StopName      string `json:"stop_name,omitempty"`
}

// Vehicle is one live vehicle position.
type Vehicle struct {
	ID        string  `json:"id"`
	Label     string  `json:"label,omitempty"`
	Status    string  `json:"current_status,omitempty"`
	Latitude  float64 `json:"latitude,omitempty"`
	Longitude float64 `json:"longitude,omitempty"`
	Speed     float64 `json:"speed,omitempty"`
}

// Alert is one service alert.
type Alert struct {
	ID          string `json:"id"`
	Header      string `json:"header"`
	Description string `json:"description,omitempty"`
	Effect      string `json:"effect,omitempty"`
	Lifecycle   string `json:"lifecycle,omitempty"`
	Severity    int    `json:"severity_level,omitempty"`
}

// stripPrefix removes an http/https host prefix from a URL and returns the path,
// used by Classify when a user pastes a full URL.
func stripPrefix(input, host string) string {
	input = strings.TrimSpace(input)
	for _, pfx := range []string{"https://" + host, "http://" + host} {
		if strings.HasPrefix(input, pfx) {
			return strings.TrimPrefix(input, pfx)
		}
	}
	return input
}
