// SPDX-License-Identifier: Apache-2.0
// Copyright (C) 2026 s0undy
// Based on cert-manager/webhook-example, modified.

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/go-logr/logr"
	extapi "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"

	"github.com/cert-manager/cert-manager/pkg/acme/webhook"
	"github.com/cert-manager/cert-manager/pkg/acme/webhook/apis/acme/v1alpha1"
	"github.com/cert-manager/cert-manager/pkg/acme/webhook/cmd"
	cmmeta "github.com/cert-manager/cert-manager/pkg/apis/meta/v1"
	logf "github.com/cert-manager/cert-manager/pkg/logs"

	"git.josefssonit.se/s0undy/cert-manager-hostup-webhook/internal/hostup"
)

const (
	defaultTTL = 60
	// Bounds each Present/CleanUp call, which the webhook library does not.
	callTimeout = 60 * time.Second
)

var GroupName = os.Getenv("GROUP_NAME")

func main() {
	if GroupName == "" {
		panic("GROUP_NAME must be specified")
	}
	cmd.RunWebhookServer(GroupName, &hostupSolver{
		log: logf.Log.WithName("hostup"),
	})
}

type hostupSolver struct {
	client kubernetes.Interface
	// The zero value discards, which tests rely on.
	log logr.Logger
	// baseURL overrides the Hostup API URL in tests.
	baseURL string
	zones   zoneCache
}

var _ webhook.Solver = (*hostupSolver)(nil)

// config is set by users in the issuer's
// spec.acme.solvers[].dns01.webhook.config field.
type config struct {
	APIKeySecretRef cmmeta.SecretKeySelector `json:"apiKeySecretRef"`
	TTL             int                      `json:"ttl,omitempty"`
}

func (s *hostupSolver) Name() string {
	return "hostup"
}

func (s *hostupSolver) Initialize(
	kubeClientConfig *rest.Config, stopCh <-chan struct{},
) error {
	cl, err := kubernetes.NewForConfig(kubeClientConfig)
	if err != nil {
		return err
	}
	s.client = cl
	return nil
}

// Present creates the challenge record. The API returns the existing record
// when an identical one exists, so repeated calls are safe.
func (s *hostupSolver) Present(ch *v1alpha1.ChallengeRequest) (err error) {
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	log := s.challengeLog(ch)
	defer func() {
		if err != nil {
			log.Error(err, "Present failed")
		}
	}()

	cfg, err := loadConfig(ch.Config)
	if err != nil {
		return err
	}
	api, zoneID, name, err := s.prepare(ctx, ch, cfg)
	if err != nil {
		return err
	}
	rec, err := api.CreateTXT(ctx, zoneID, name, ch.Key, cfg.TTL)
	if err != nil {
		s.forgetZone(zoneID, err)
		return fmt.Errorf("creating TXT record %s: %w", ch.ResolvedFQDN, err)
	}
	log.Info("Present created the TXT record", "recordID", rec.ID)
	return nil
}

// CleanUp deletes only the records holding this challenge's key, so other
// challenges for the same name keep theirs.
func (s *hostupSolver) CleanUp(ch *v1alpha1.ChallengeRequest) (err error) {
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	log := s.challengeLog(ch)
	defer func() {
		if err != nil {
			log.Error(err, "CleanUp failed")
		}
	}()

	cfg, err := loadConfig(ch.Config)
	if err != nil {
		return err
	}
	api, zoneID, name, err := s.prepare(ctx, ch, cfg)
	if errors.Is(err, hostup.ErrZoneNotFound) {
		// cert-manager keeps the Challenge's finalizer until CleanUp
		// succeeds, so failing here would block it forever.
		log.Error(err, "CleanUp skipped, the TXT record may be left behind")
		return nil
	}
	if err != nil {
		return err
	}
	recs, err := api.ListTXT(ctx, zoneID, name)
	if err != nil {
		s.forgetZone(zoneID, err)
		return fmt.Errorf("listing TXT records %s: %w", ch.ResolvedFQDN, err)
	}
	var deleted []string
	for _, r := range recs {
		if r.Value != ch.Key {
			continue
		}
		if err := api.DeleteRecord(ctx, zoneID, r.ID); err != nil {
			s.forgetZone(zoneID, err)
			return fmt.Errorf("deleting TXT record %s (%s): %w",
				ch.ResolvedFQDN, r.ID, err)
		}
		deleted = append(deleted, r.ID)
	}
	log.Info("CleanUp deleted the matching TXT records",
		"recordIDs", deleted)
	return nil
}

// challengeLog returns a logger for one challenge. It must not carry the
// API key or ch.Key, the challenge token.
func (s *hostupSolver) challengeLog(
	ch *v1alpha1.ChallengeRequest,
) logr.Logger {
	return s.log.WithValues("dnsName", ch.DNSName, "zone", ch.ResolvedZone,
		"fqdn", ch.ResolvedFQDN)
}

// prepare returns an API client, the zone ID and the record name relative
// to the zone.
func (s *hostupSolver) prepare(
	ctx context.Context, ch *v1alpha1.ChallengeRequest, cfg config,
) (*hostup.Client, string, string, error) {
	key, err := s.apiKey(ctx, ch.ResourceNamespace, cfg.APIKeySecretRef)
	if err != nil {
		return nil, "", "", err
	}
	api := hostup.New(key)
	if s.baseURL != "" {
		api.BaseURL = s.baseURL
	}

	name, err := relativeName(ch.ResolvedFQDN, ch.ResolvedZone)
	if err != nil {
		return nil, "", "", err
	}
	zoneName := strings.ToLower(strings.TrimSuffix(ch.ResolvedZone, "."))
	cacheKey := newZoneCacheKey(key, zoneName)
	if id, ok := s.zones.get(cacheKey, time.Now()); ok {
		return api, id, name, nil
	}
	zone, err := api.FindZone(ctx, zoneName)
	if errors.Is(err, hostup.ErrZoneNotFound) {
		return nil, "", "", fmt.Errorf("finding zone %s (is the API key "+
			"allowed to manage it?): %w", zoneName, err)
	}
	if err != nil {
		return nil, "", "", fmt.Errorf("finding zone %s: %w", zoneName, err)
	}
	s.zones.put(cacheKey, zone.ID, time.Now())
	return api, zone.ID, name, nil
}

// forgetZone drops a cached zone ID that the API no longer knows, so that
// cert-manager's retry looks the zone up again.
func (s *hostupSolver) forgetZone(zoneID string, err error) {
	if errors.Is(err, hostup.ErrZoneNotFound) {
		s.zones.forget(zoneID)
	}
}

func (s *hostupSolver) apiKey(
	ctx context.Context, namespace string, ref cmmeta.SecretKeySelector,
) (string, error) {
	if ref.Name == "" || ref.Key == "" {
		return "", fmt.Errorf("apiKeySecretRef.name and " +
			"apiKeySecretRef.key must be set")
	}
	sec, err := s.client.CoreV1().Secrets(namespace).Get(ctx, ref.Name,
		metav1.GetOptions{})
	if err != nil {
		return "", fmt.Errorf("reading secret %s/%s: %w", namespace,
			ref.Name, err)
	}
	key := strings.TrimSpace(string(sec.Data[ref.Key]))
	if key == "" {
		return "", fmt.Errorf("secret %s/%s has no value for key %q",
			namespace, ref.Name, ref.Key)
	}
	return key, nil
}

// relativeName returns fqdn relative to zone, or "@" for the zone apex.
func relativeName(fqdn, zone string) (string, error) {
	f := strings.ToLower(strings.TrimSuffix(fqdn, "."))
	z := strings.ToLower(strings.TrimSuffix(zone, "."))
	if z == "" {
		return "", fmt.Errorf("resolved zone is empty")
	}
	if f == z {
		return "@", nil
	}
	name, ok := strings.CutSuffix(f, "."+z)
	if !ok || name == "" {
		return "", fmt.Errorf("%s is not inside zone %s", fqdn, zone)
	}
	return name, nil
}

func loadConfig(cfgJSON *extapi.JSON) (config, error) {
	cfg := config{TTL: defaultTTL}
	if cfgJSON == nil {
		return cfg, fmt.Errorf("solver config is missing; " +
			"apiKeySecretRef is required")
	}
	if err := json.Unmarshal(cfgJSON.Raw, &cfg); err != nil {
		return cfg, fmt.Errorf("decoding solver config: %w", err)
	}
	if cfg.TTL < 60 || cfg.TTL > 86400 {
		return cfg, fmt.Errorf("ttl %d is outside 60-86400", cfg.TTL)
	}
	return cfg, nil
}
