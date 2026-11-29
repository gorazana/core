package brand

import (
	"crypto/rand"
	"encoding/hex"
	"sync"
	"time"
)

const previewLifetime = 10 * time.Minute
const previewCapacity = 128

type preview struct {
	owner, document string
	expires         time.Time
}

// Previews holds bounded, short-lived drafts. Owner binds a draft to the
// authenticated account and trusted host realm that created it.
type Previews struct {
	mu      sync.Mutex
	entries map[string]preview
	Now     func() time.Time
}

func (p *Previews) now() time.Time {
	if p.Now != nil {
		return p.Now()
	}
	return time.Now()
}

func (p *Previews) Put(owner, document string) (string, error) {
	canonical, err := Normalise(document)
	if err != nil {
		return "", err
	}
	key := make([]byte, 16)
	if _, err := rand.Read(key); err != nil {
		return "", err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.entries == nil {
		p.entries = map[string]preview{}
	}
	now := p.now()
	for id, entry := range p.entries {
		if !entry.expires.After(now) {
			delete(p.entries, id)
		}
	}
	// Keep at most four drafts per owner, evicting the oldest before insertion.
	for _, bound := range []struct {
		owner string
		limit int
	}{{owner, 4}, {"", previewCapacity}} {
		count := 0
		oldest := ""
		for id, entry := range p.entries {
			if bound.owner != "" && entry.owner != bound.owner {
				continue
			}
			count++
			if oldest == "" || entry.expires.Before(p.entries[oldest].expires) {
				oldest = id
			}
		}
		if count >= bound.limit {
			delete(p.entries, oldest)
		}
	}
	id := hex.EncodeToString(key)
	p.entries[id] = preview{owner: owner, document: canonical, expires: now.Add(previewLifetime)}
	return id, nil
}

func (p *Previews) Get(owner, id string) (string, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	entry, ok := p.entries[id]
	if !ok || entry.owner != owner || !entry.expires.After(p.now()) {
		return "", false
	}
	return entry.document, true
}
