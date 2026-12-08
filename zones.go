// SPDX-License-Identifier: Apache-2.0
// Copyright (C) 2026 s0undy

package main

import (
	"crypto/sha256"
	"sync"
	"time"
)

// zoneCacheTTL bounds how long a zone ID is reused without looking the zone
// up again. Zone IDs are stable, but a key's zone restriction can change.
const zoneCacheTTL = time.Hour

// zoneCache remembers zone IDs per API key and zone name, so that a
// challenge's CleanUp, and further challenges in the same zone, skip the
// zone lookup. The zero value is ready to use.
type zoneCache struct {
	mu      sync.Mutex
	entries map[zoneCacheKey]zoneCacheEntry
}

type zoneCacheKey struct {
	// A hash, so that the cache does not hold on to API keys.
	apiKey [sha256.Size]byte
	zone   string
}

type zoneCacheEntry struct {
	id      string
	expires time.Time
}

func newZoneCacheKey(apiKey, zone string) zoneCacheKey {
	return zoneCacheKey{apiKey: sha256.Sum256([]byte(apiKey)), zone: zone}
}

func (c *zoneCache) get(k zoneCacheKey, now time.Time) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[k]
	if !ok || !now.Before(e.expires) {
		return "", false
	}
	return e.id, true
}

func (c *zoneCache) put(k zoneCacheKey, id string, now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = map[zoneCacheKey]zoneCacheEntry{}
	}
	for ek, e := range c.entries {
		if !now.Before(e.expires) {
			delete(c.entries, ek)
		}
	}
	c.entries[k] = zoneCacheEntry{id: id, expires: now.Add(zoneCacheTTL)}
}

// forget drops every entry for zone ID id.
func (c *zoneCache) forget(id string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for k, e := range c.entries {
		if e.id == id {
			delete(c.entries, k)
		}
	}
}
