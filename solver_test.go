package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	corev1 "k8s.io/api/core/v1"
	extapi "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"

	"github.com/cert-manager/cert-manager/pkg/acme/webhook/apis/acme/v1alpha1"

	"git.josefssonit.se/s0undy/cert-manager-hostup-webhook/internal/hostup"
)

func TestRelativeName(t *testing.T) {
	tests := []struct {
		fqdn, zone, want string
		wantErr          bool
	}{
		{
			"_acme-challenge.example.com.", "example.com.",
			"_acme-challenge", false,
		},
		{
			"_acme-challenge.a.b.example.com.", "example.com.",
			"_acme-challenge.a.b", false,
		},
		{
			"_acme-challenge.example.com", "example.com", "_acme-challenge",
			false,
		},
		{
			"_ACME-Challenge.Example.COM.", "example.com.",
			"_acme-challenge", false,
		},
		{"example.com.", "example.com.", "@", false},
		{
			"_acme-challenge.xn--rksmrgs-5wao1o.se.", "xn--rksmrgs-5wao1o.se.",
			"_acme-challenge", false,
		},
		{"_acme-challenge.notexample.com.", "example.com.", "", true},
		{"_acme-challenge.example.org.", "example.com.", "", true},
		{"_acme-challenge.example.com.", "", "", true},
	}
	for _, tt := range tests {
		got, err := relativeName(tt.fqdn, tt.zone)
		if (err != nil) != tt.wantErr || got != tt.want {
			t.Errorf("relativeName(%q, %q) = %q, %v; want %q, err %v",
				tt.fqdn, tt.zone, got, err, tt.want, tt.wantErr)
		}
	}
}

func TestLoadConfig(t *testing.T) {
	cfg, err := loadConfig(&extapi.JSON{Raw: []byte(
		`{"apiKeySecretRef":{"name":"hostup","key":"api-key"}}`)})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.TTL != defaultTTL || cfg.APIKeySecretRef.Name != "hostup" ||
		cfg.APIKeySecretRef.Key != "api-key" {
		t.Errorf("cfg = %+v", cfg)
	}
	for _, raw := range []string{`{"ttl":30}`, `{"ttl":90000}`, `{`} {
		if _, err := loadConfig(&extapi.JSON{Raw: []byte(raw)}); err == nil {
			t.Errorf("loadConfig(%s) succeeded, want error", raw)
		}
	}
	if _, err := loadConfig(nil); err == nil {
		t.Error("loadConfig(nil) succeeded, want error")
	}
}

// fakeHostup mimics the Hostup API behaviour verified in
// docs/hostup-api-notes.md.
type fakeHostup struct {
	mu      sync.Mutex
	zone    string
	records map[string]hostup.Record
	nextID  int
}

func (f *fakeHostup) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.Header.Get("Authorization") != "Bearer sk_live_test" {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = fmt.Fprint(w, `{"status":401,"code":"unauthorized"}`)
		return
	}
	recordsPath := "/dns-zones/zone_1/records"
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/dns-zones":
		data := []hostup.Zone{}
		if strings.EqualFold(r.URL.Query().Get("name"), f.zone) {
			data = append(data, hostup.Zone{ID: "zone_1", Name: f.zone})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
	case r.Method == http.MethodGet && r.URL.Path == recordsPath:
		name := f.fqdn(r.URL.Query().Get("name"))
		recs := []hostup.Record{}
		for _, rec := range f.records {
			if rec.Name == name {
				recs = append(recs, rec)
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"records": recs})
	case r.Method == http.MethodPost && r.URL.Path == recordsPath:
		var in hostup.Record
		_ = json.NewDecoder(r.Body).Decode(&in)
		in.Name = f.fqdn(in.Name)
		w.WriteHeader(http.StatusCreated)
		for _, rec := range f.records {
			if rec.Name == in.Name && rec.Value == in.Value {
				_ = json.NewEncoder(w).Encode(rec)
				return
			}
		}
		f.nextID++
		in.ID = fmt.Sprintf("drr_%d", f.nextID)
		f.records[in.ID] = in
		_ = json.NewEncoder(w).Encode(in)
	case r.Method == http.MethodDelete &&
		strings.HasPrefix(r.URL.Path, recordsPath+"/"):
		delete(f.records, strings.TrimPrefix(r.URL.Path, recordsPath+"/"))
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func (f *fakeHostup) fqdn(name string) string {
	name = strings.ToLower(name)
	if name == "@" || name == "" {
		return f.zone
	}
	if strings.HasSuffix(name, "."+f.zone) {
		return name
	}
	return name + "." + f.zone
}

func (f *fakeHostup) values() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var v []string
	for _, rec := range f.records {
		v = append(v, rec.Value)
	}
	return v
}

func newTestSolver(t *testing.T) (*hostupSolver, *fakeHostup) {
	t.Helper()
	api := &fakeHostup{
		zone:    "example.com",
		records: map[string]hostup.Record{},
	}
	srv := httptest.NewServer(api)
	t.Cleanup(srv.Close)
	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "hostup", Namespace: "certs"},
		Data: map[string][]byte{
			"api-key":   []byte("sk_live_test\n"),
			"wrong-key": []byte("sk_live_wrong"),
		},
	}
	return &hostupSolver{
		client:  fake.NewClientset(secret),
		baseURL: srv.URL,
	}, api
}

func challenge(key string) *v1alpha1.ChallengeRequest {
	return &v1alpha1.ChallengeRequest{
		Key:               key,
		ResourceNamespace: "certs",
		ResolvedFQDN:      "_acme-challenge.example.com.",
		ResolvedZone:      "example.com.",
		Config: &extapi.JSON{Raw: []byte(
			`{"apiKeySecretRef":{"name":"hostup","key":"api-key"}}`)},
	}
}

func TestPresentAndCleanUp(t *testing.T) {
	s, api := newTestSolver(t)
	a, b := challenge("key-a"), challenge("key-b")

	for _, ch := range []*v1alpha1.ChallengeRequest{a, a, b} {
		if err := s.Present(ch); err != nil {
			t.Fatalf("Present(%s): %v", ch.Key, err)
		}
	}
	if got := api.values(); len(got) != 2 {
		t.Fatalf("after Present: values = %v, want key-a and key-b", got)
	}

	if err := s.CleanUp(a); err != nil {
		t.Fatalf("CleanUp: %v", err)
	}
	if got := api.values(); len(got) != 1 || got[0] != "key-b" {
		t.Fatalf("after CleanUp(a): values = %v, want [key-b]", got)
	}

	if err := s.CleanUp(a); err != nil {
		t.Fatalf("repeated CleanUp: %v", err)
	}
	if err := s.CleanUp(b); err != nil {
		t.Fatalf("CleanUp(b): %v", err)
	}
	if got := api.values(); len(got) != 0 {
		t.Fatalf("after CleanUp(b): values = %v, want none", got)
	}
}

func TestPresentErrors(t *testing.T) {
	s, _ := newTestSolver(t)

	ch := challenge("k")
	ch.ResolvedZone = "other.com."
	ch.ResolvedFQDN = "_acme-challenge.other.com."
	if err := s.Present(ch); err == nil ||
		!strings.Contains(err.Error(), "finding zone other.com (is the "+
			"API key allowed to manage it?)") {
		t.Errorf("unknown zone: err = %v", err)
	}

	ch = challenge("k")
	ch.Config = &extapi.JSON{Raw: []byte(
		`{"apiKeySecretRef":{"name":"hostup","key":"wrong-key"}}`)}
	if err := s.Present(ch); err == nil ||
		!strings.Contains(err.Error(), "401 unauthorized") ||
		strings.Contains(err.Error(), "allowed to manage") {
		t.Errorf("invalid key: err = %v", err)
	}

	ch = challenge("k")
	ch.ResourceNamespace = "elsewhere"
	if err := s.Present(ch); err == nil ||
		!strings.Contains(err.Error(), "reading secret elsewhere/hostup") {
		t.Errorf("missing secret: err = %v", err)
	}

	ch = challenge("k")
	ch.Config = &extapi.JSON{Raw: []byte(
		`{"apiKeySecretRef":{"name":"hostup","key":"nope"}}`)}
	if err := s.Present(ch); err == nil ||
		!strings.Contains(err.Error(), `no value for key "nope"`) {
		t.Errorf("missing secret key: err = %v", err)
	}
}

func TestCleanUpErrors(t *testing.T) {
	s, _ := newTestSolver(t)

	ch := challenge("k")
	ch.ResolvedZone = "other.com."
	ch.ResolvedFQDN = "_acme-challenge.other.com."
	if err := s.CleanUp(ch); err != nil {
		t.Errorf("unknown zone: err = %v, want nil", err)
	}

	ch = challenge("k")
	ch.Config = &extapi.JSON{Raw: []byte(
		`{"apiKeySecretRef":{"name":"hostup","key":"wrong-key"}}`)}
	if err := s.CleanUp(ch); err == nil ||
		!strings.Contains(err.Error(), "401 unauthorized") {
		t.Errorf("invalid key: err = %v", err)
	}
}
