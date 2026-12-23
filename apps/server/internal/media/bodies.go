package media

import (
	"bytes"
	"container/list"
	"maps"
	"net/http"
	"net/url"
	"sync"
	"time"
)

// bodyLife is how long a body nobody asks for stays in memory.
const bodyLife = 10 * time.Minute

// bodyOverhead is about what an entry takes besides its strings and its bytes: without it, a segment asked for in ranges of
// a few bytes would fill the memory with entries that weigh nothing.
const bodyOverhead = 512

type bodyKey struct{ scope, url, byteRange string }

// body is one complete upstream answer: a media resource with the headers it was served with, or the raw playlist found
// at the playlist address (rewritten for each viewer).
type body struct {
	playlist *url.URL
	// laid is the layout of a finished playlist, without addresses when its resources cannot be numbered.
	laid   layout
	status int
	header http.Header
	data   []byte
}

func finished(playlist []byte) bool {
	for line := range bytes.Lines(playlist) {
		if string(bytes.TrimSpace(line)) == "#EXT-X-ENDLIST" {
			return true
		}
	}
	return false
}

func playlistBody(base *url.URL, data []byte) *body {
	list := &body{playlist: base, data: data}
	if finished(data) {
		list.laid = layOut(data, base)
	}
	return list
}

func (b *body) size() int { return len(b.data) + b.laid.size }

func (b *body) write(w http.ResponseWriter) error {
	maps.Copy(w.Header(), b.header)
	w.WriteHeader(b.status)
	if _, err := w.Write(b.data); err != nil {
		abort()
	}
	return nil
}

type keptBody struct {
	key  bodyKey
	body *body
	cost int
	used time.Time
}

func costOf(key bodyKey, b *body) int {
	cost := bodyOverhead + len(key.scope) + len(key.url) + len(key.byteRange) + b.size()
	for name, values := range b.header {
		cost += len(name)
		for _, value := range values {
			cost += len(value)
		}
	}
	return cost
}

// bodyCache keeps the bodies used last, up to max bytes together.
type bodyCache struct {
	max int
	now func() time.Time

	mu    sync.Mutex
	size  int
	items map[bodyKey]*list.Element
	order *list.List
}

func newBodyCache(max int, now func() time.Time) *bodyCache {
	return &bodyCache{max: max, now: now, items: make(map[bodyKey]*list.Element), order: list.New()}
}

// maxItem keeps one large resource from emptying the cache.
func (c *bodyCache) maxItem() int { return c.max / 8 }

func (c *bodyCache) fits(key bodyKey, b *body) bool { return costOf(key, b) <= c.maxItem() }

func (c *bodyCache) get(key bodyKey) (*body, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	element := c.items[key]
	if element == nil {
		return nil, false
	}
	kept := element.Value.(*keptBody)
	kept.used = c.now()
	c.order.MoveToFront(element)
	return kept.body, true
}

func (c *bodyCache) put(key bodyKey, b *body) {
	cost := costOf(key, b)
	if cost > c.maxItem() {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if element := c.items[key]; element != nil {
		c.removeLocked(element)
	}
	c.items[key] = c.order.PushFront(&keptBody{key: key, body: b, cost: cost, used: c.now()})
	c.size += cost
	for c.size > c.max {
		c.removeLocked(c.order.Back())
	}
}

func (c *bodyCache) removeLocked(element *list.Element) {
	kept := c.order.Remove(element).(*keptBody)
	delete(c.items, kept.key)
	c.size -= kept.cost
}

func (c *bodyCache) purge() {
	c.mu.Lock()
	defer c.mu.Unlock()
	limit := c.now().Add(-bodyLife)
	for element := c.order.Back(); element != nil && element.Value.(*keptBody).used.Before(limit); element = c.order.Back() {
		c.removeLocked(element)
	}
}
