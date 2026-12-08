// SPDX-License-Identifier: Apache-2.0
// Copyright (C) 2026 s0undy

package hostup

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func newTestClient(t *testing.T, h http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	c := New("sk_test_key")
	c.BaseURL = srv.URL
	return c
}

func TestFindZone(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer sk_test_key" {
			t.Errorf("Authorization = %q", got)
		}
		if r.URL.Path != "/dns-zones" ||
			r.URL.Query().Get("name") != "example.com" {
			t.Errorf("unexpected request %s", r.URL)
		}
		_, _ = io.WriteString(w, `{"data":[{"id":"zone_1",`+
			`"name":"example.com","status":"active",`+
			`"recordCount":null}],"hasMore":false}`)
	})
	z, err := c.FindZone(t.Context(), "example.com")
	if err != nil {
		t.Fatal(err)
	}
	if z.ID != "zone_1" {
		t.Errorf("ID = %q", z.ID)
	}
}

func TestFindZoneMissing(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w,
			`{"data":[],"hasMore":false,"nextCursor":null}`)
	})
	_, err := c.FindZone(t.Context(), "example.com")
	if !errors.Is(err, ErrZoneNotFound) {
		t.Fatalf("err = %v, want ErrZoneNotFound", err)
	}
}

func TestListTXT(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.URL.Path != "/dns-zones/zone_1/records" ||
			q.Get("type") != "TXT" || q.Get("name") != "_acme-challenge" {
			t.Errorf("unexpected request %s", r.URL)
		}
		_, _ = io.WriteString(w, `{"zone":{"id":"zone_1"},"records":[`+
			`{"id":"drr_1","type":"TXT",`+
			`"name":"_acme-challenge.example.com","value":"a","ttl":60},`+
			`{"id":"drr_2","type":"TXT",`+
			`"name":"_acme-challenge.example.com","value":"b","ttl":60}]}`)
	})
	recs, err := c.ListTXT(t.Context(), "zone_1", "_acme-challenge")
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 2 || recs[1].ID != "drr_2" || recs[1].Value != "b" {
		t.Errorf("records = %+v", recs)
	}
}

func TestCreateTXT(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost ||
			r.URL.Path != "/dns-zones/zone_1/records" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL)
		}
		if ct := r.Header.Get("Content-Type"); ct != "application/json" {
			t.Errorf("Content-Type = %q", ct)
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		want := map[string]any{
			"type": "TXT", "name": "_acme-challenge",
			"value": "key", "ttl": float64(60),
		}
		for k, v := range want {
			if body[k] != v {
				t.Errorf("body[%q] = %v, want %v", k, body[k], v)
			}
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, `{"id":"drr_1","type":"TXT",`+
			`"name":"_acme-challenge.example.com","value":"key","ttl":60}`)
	})
	rec, err := c.CreateTXT(t.Context(), "zone_1", "_acme-challenge", "key",
		60)
	if err != nil {
		t.Fatal(err)
	}
	if rec.ID != "drr_1" {
		t.Errorf("ID = %q", rec.ID)
	}
}

func TestDeleteRecord(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete ||
			r.URL.Path != "/dns-zones/zone_1/records/drr_1" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	if err := c.DeleteRecord(t.Context(), "zone_1", "drr_1"); err != nil {
		t.Fatal(err)
	}
}

func TestErrors(t *testing.T) {
	tests := []struct {
		name     string
		status   int
		body     string
		wantCode string
		wantReq  string
	}{
		{
			name:   "problem details",
			status: http.StatusNotFound,
			body: `{"type":"https://developer.hostup.se/errors/` +
				`dns_zone_not_found","title":"DNS zone not found",` +
				`"status":404,"detail":"The requested DNS zone could not ` +
				`be found.","code":"dns_zone_not_found",` +
				`"requestId":"req-1"}`,
			wantCode: "dns_zone_not_found",
			wantReq:  "req-1",
		},
		{
			name:   "unauthorized",
			status: http.StatusUnauthorized,
			body: `{"status":401,"code":"unauthorized",` +
				`"detail":"Authentication is required.","requestId":"req-2"}`,
			wantCode: "unauthorized",
			wantReq:  "req-2",
		},
		{
			name:     "rate limited",
			status:   http.StatusTooManyRequests,
			body:     `{"status":429,"code":"rate_limit_exceeded"}`,
			wantCode: "rate_limit_exceeded",
		},
		{
			name:     "plain text",
			status:   http.StatusInternalServerError,
			body:     "upstream exploded",
			wantCode: "Internal Server Error",
		},
		{
			name:     "gateway json",
			status:   http.StatusGatewayTimeout,
			body:     `{"error":"TIMEOUT"}`,
			wantCode: "Gateway Timeout",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := newTestClient(t,
				func(w http.ResponseWriter, r *http.Request) {
					w.WriteHeader(tt.status)
					_, _ = io.WriteString(w, tt.body)
				})
			_, err := c.ListTXT(t.Context(), "zone_1", "x")
			var apiErr *Error
			if !errors.As(err, &apiErr) {
				t.Fatalf("err = %v, want *Error", err)
			}
			if apiErr.Status != tt.status || apiErr.Code != tt.wantCode ||
				apiErr.RequestID != tt.wantReq {
				t.Errorf("err = %+v", apiErr)
			}
			if got, want := errors.Is(err, ErrZoneNotFound),
				tt.wantCode == "dns_zone_not_found"; got != want {
				t.Errorf("errors.Is(err, ErrZoneNotFound) = %v", got)
			}
		})
	}
}
