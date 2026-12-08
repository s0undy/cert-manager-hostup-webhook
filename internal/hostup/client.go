// SPDX-License-Identifier: Apache-2.0
// Copyright (C) 2026 s0undy

// Package hostup is a minimal client for the Hostup v2 DNS API.
package hostup

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

const (
	DefaultBaseURL = "https://cloud.hostup.se/api/v2"
	userAgent      = "cert-manager-hostup-webhook"
)

var ErrZoneNotFound = errors.New("hostup: zone not found")

type Client struct {
	BaseURL    string
	APIKey     string
	HTTPClient *http.Client
}

func New(apiKey string) *Client {
	return &Client{
		BaseURL:    DefaultBaseURL,
		APIKey:     apiKey,
		HTTPClient: &http.Client{Timeout: 30 * time.Second},
	}
}

type Zone struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`
}

type Record struct {
	ID    string `json:"id"`
	Type  string `json:"type"`
	Name  string `json:"name"`
	Value string `json:"value"`
	TTL   int    `json:"ttl"`
}

// Error is an RFC 7807 problem returned by the API.
type Error struct {
	Status    int    `json:"status"`
	Code      string `json:"code"`
	Detail    string `json:"detail"`
	RequestID string `json:"requestId"`
}

func (e *Error) Error() string {
	return fmt.Sprintf("hostup: %d %s: %s (requestId %s)",
		e.Status, e.Code, e.Detail, e.RequestID)
}

// Is makes a dns_zone_not_found error match ErrZoneNotFound.
func (e *Error) Is(target error) bool {
	return target == ErrZoneNotFound && e.Code == "dns_zone_not_found"
}

// FindZone returns the zone named name, or ErrZoneNotFound if the API key
// cannot see it.
func (c *Client) FindZone(ctx context.Context, name string) (*Zone, error) {
	var resp struct {
		Data []Zone `json:"data"`
	}
	q := url.Values{"name": {name}}
	if err := c.do(ctx, http.MethodGet, "/dns-zones?"+q.Encode(), nil,
		&resp); err != nil {
		return nil, err
	}
	if len(resp.Data) == 0 {
		return nil, fmt.Errorf("%w: %s", ErrZoneNotFound, name)
	}
	return &resp.Data[0], nil
}

// ListTXT returns the TXT records in the zone whose owner name is name,
// given relative to the zone or fully qualified.
func (c *Client) ListTXT(
	ctx context.Context, zoneID, name string,
) ([]Record, error) {
	var resp struct {
		Records []Record `json:"records"`
	}
	q := url.Values{"type": {"TXT"}, "name": {name}}
	path := "/dns-zones/" + url.PathEscape(zoneID) + "/records?" + q.Encode()
	if err := c.do(ctx, http.MethodGet, path, nil, &resp); err != nil {
		return nil, err
	}
	return resp.Records, nil
}

// CreateTXT creates a TXT record; name is relative to the zone. Creating a
// record identical to an existing one returns the existing record.
func (c *Client) CreateTXT(
	ctx context.Context, zoneID, name, value string, ttl int,
) (*Record, error) {
	body := map[string]any{
		"type":  "TXT",
		"name":  name,
		"value": value,
		"ttl":   ttl,
	}
	var rec Record
	path := "/dns-zones/" + url.PathEscape(zoneID) + "/records"
	if err := c.do(ctx, http.MethodPost, path, body, &rec); err != nil {
		return nil, err
	}
	return &rec, nil
}

// DeleteRecord deletes a record. The API reports success even when the
// record does not exist.
func (c *Client) DeleteRecord(ctx context.Context, zoneID, id string) error {
	path := "/dns-zones/" + url.PathEscape(zoneID) + "/records/" +
		url.PathEscape(id)
	return c.do(ctx, http.MethodDelete, path, nil, nil)
}

func (c *Client) do(
	ctx context.Context, method, path string, in, out any,
) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.APIKey)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", userAgent)
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}

	if resp.StatusCode >= 300 {
		apiErr := &Error{}
		if json.Unmarshal(b, apiErr) != nil || apiErr.Code == "" {
			apiErr.Code = http.StatusText(resp.StatusCode)
			apiErr.Detail = truncate(string(b), 200)
		}
		apiErr.Status = resp.StatusCode
		return apiErr
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(b, out); err != nil {
		return fmt.Errorf("hostup: decoding %s %s response: %w",
			method, path, err)
	}
	return nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
