//go:build conformance

package main

import (
	"os"
	"testing"
	"time"

	acmetest "github.com/cert-manager/cert-manager/test/acme"
)

// TestRunsSuite runs cert-manager's DNS01 conformance suite against the real
// Hostup API. It needs TEST_ZONE_NAME (with a trailing dot) and
// testdata/hostup/secret.yaml; see testdata/hostup/secret.yaml.example.
func TestRunsSuite(t *testing.T) {
	zone := os.Getenv("TEST_ZONE_NAME")
	if zone == "" {
		t.Skip("TEST_ZONE_NAME is not set")
	}
	fixture := acmetest.NewFixture(&hostupSolver{},
		acmetest.SetResolvedZone(zone),
		acmetest.SetAllowAmbientCredentials(false),
		acmetest.SetManifestPath("testdata/hostup"),
		acmetest.SetPropagationLimit(5*time.Minute),
	)
	fixture.RunConformance(t)
}
