// SPDX-License-Identifier: Apache-2.0
// Copyright (C) 2026 s0undy
// Based on cert-manager/webhook-example, modified.

//go:build conformance

package main

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	acmetest "github.com/cert-manager/cert-manager/test/acme"
	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/yaml"

	"git.josefssonit.se/s0undy/cert-manager-hostup-webhook/internal/hostup"
)

// testRecordName is the record name cert-manager's suite uses by default.
const testRecordName = "cert-manager-dns01-tests"

// TestRunsSuite runs cert-manager's DNS01 conformance suite against the real
// Hostup API. It needs TEST_ZONE_NAME (with a trailing dot) and
// testdata/hostup/secret.yaml; see testdata/hostup/secret.yaml.example.
func TestRunsSuite(t *testing.T) {
	zone := os.Getenv("TEST_ZONE_NAME")
	if zone == "" {
		t.Skip("TEST_ZONE_NAME is not set")
	}
	api := testClient(t)
	t.Cleanup(func() { checkNoLeftovers(t, api, zone) })

	fixture := acmetest.NewFixture(&hostupSolver{},
		acmetest.SetResolvedZone(zone),
		acmetest.SetAllowAmbientCredentials(false),
		acmetest.SetStrict(true),
		acmetest.SetManifestPath("testdata/hostup"),
		acmetest.SetPropagationLimit(5*time.Minute),
	)
	fixture.RunConformance(t)
}

// testClient returns a client using the key from the suite's Secret.
func testClient(t *testing.T) *hostup.Client {
	t.Helper()
	b, err := os.ReadFile("testdata/hostup/secret.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var secret corev1.Secret
	if err := yaml.Unmarshal(b, &secret); err != nil {
		t.Fatalf("parsing secret.yaml: %v", err)
	}
	key := strings.TrimSpace(secret.StringData["api-key"])
	if key == "" {
		t.Fatal("secret.yaml has no stringData api-key")
	}
	return hostup.New(key)
}

// checkNoLeftovers fails the test if the suite left records in the zone,
// which would mean CleanUp missed some.
func checkNoLeftovers(t *testing.T, api *hostup.Client, zone string) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	z, err := api.FindZone(ctx, strings.TrimSuffix(zone, "."))
	if err != nil {
		t.Errorf("checking for leftover records: %v", err)
		return
	}
	recs, err := api.ListTXT(ctx, z.ID, testRecordName)
	if err != nil {
		t.Errorf("checking for leftover records: %v", err)
		return
	}
	for _, r := range recs {
		t.Errorf("leftover record %s (id %s) value %q",
			r.Name, r.ID, r.Value)
	}
}
