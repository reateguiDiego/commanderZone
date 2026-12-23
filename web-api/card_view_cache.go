package main

import (
	"container/list"
	"context"
	"encoding/json"
	"sort"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"
)

const cardViewCacheEntries = 8192
const cardViewCacheBytes = 32 * 1024 * 1024

type cardViewKey struct {
	revision         int64
	id               string
	lang             string
	preserveIdentity bool
}

type cardViewEntry struct {
	key  cardViewKey
	body []byte
}

type cardViewCache struct {
	mu      sync.Mutex
	entries map[cardViewKey]*list.Element
	order   list.List
	bytes   int
	flights singleflight.Group
}

func (c *cardViewCache) get(key cardViewKey) ([]byte, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[key]
	if !ok {
		return nil, false
	}
	c.order.MoveToFront(entry)
	return entry.Value.(cardViewEntry).body, true
}

func (c *cardViewCache) put(key cardViewKey, body []byte) {
	if len(body) > cardViewCacheBytes {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = make(map[cardViewKey]*list.Element)
	}
	if previous := c.entries[key]; previous != nil {
		c.bytes -= len(previous.Value.(cardViewEntry).body)
		c.order.Remove(previous)
		delete(c.entries, key)
	}
	for len(c.entries) >= cardViewCacheEntries || c.bytes+len(body) > cardViewCacheBytes {
		oldest := c.order.Back()
		entry := oldest.Value.(cardViewEntry)
		delete(c.entries, entry.key)
		c.bytes -= len(entry.body)
		c.order.Remove(oldest)
	}
	c.entries[key] = c.order.PushFront(cardViewEntry{key: key, body: body})
	c.bytes += len(body)
}

func uniqueCardViewIDs(ids []string) []string {
	seen := make(map[string]bool, len(ids))
	unique := make([]string, 0, len(ids))
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			unique = append(unique, id)
		}
	}
	return unique
}

// Cached JSON is immutable. Every caller decodes its own nested maps and slices.
func (c *cardViewCache) load(ctx context.Context, revision int64, ids []string, lang string, preserveIdentity bool, loader func(context.Context, []string, string, bool) (map[string]map[string]any, error)) (map[string]map[string]any, error) {
	out := make(map[string]map[string]any, len(ids))
	missing := make([]string, 0, len(ids))
	key := func(id string) cardViewKey {
		return cardViewKey{revision: revision, id: id, lang: lang, preserveIdentity: preserveIdentity}
	}
	for _, id := range uniqueCardViewIDs(ids) {
		if body, ok := c.get(key(id)); ok {
			var view map[string]any
			if err := json.Unmarshal(body, &view); err != nil {
				return nil, err
			}
			if view != nil {
				out[id] = view
			}
		} else {
			missing = append(missing, id)
		}
	}
	if len(missing) == 0 {
		return out, nil
	}
	sort.Strings(missing)
	flightKey, err := json.Marshal(struct {
		Revision         int64
		IDs              []string
		Lang             string
		PreserveIdentity bool
	}{revision, missing, lang, preserveIdentity})
	if err != nil {
		return nil, err
	}
	result := c.flights.DoChan(string(flightKey), func() (any, error) {
		work, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		defer cancel()
		bodies := make(map[string][]byte, len(missing))
		needed := make([]string, 0, len(missing))
		for _, id := range missing {
			if body, ok := c.get(key(id)); ok {
				bodies[id] = body
			} else {
				needed = append(needed, id)
			}
		}
		if len(needed) == 0 {
			return bodies, nil
		}
		views, err := loader(work, needed, lang, preserveIdentity)
		if err != nil {
			return nil, err
		}
		for _, id := range needed {
			body, err := json.Marshal(views[id])
			if err != nil {
				return nil, err
			}
			bodies[id] = body
			c.put(key(id), body)
		}
		return bodies, nil
	})
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case loaded := <-result:
		if loaded.Err != nil {
			return nil, loaded.Err
		}
		for id, body := range loaded.Val.(map[string][]byte) {
			var view map[string]any
			if err := json.Unmarshal(body, &view); err != nil {
				return nil, err
			}
			if view != nil {
				out[id] = view
			}
		}
		return out, nil
	}
}
