package termimg

import (
	"fmt"
	"image/color"
	"sync"
)

// DefaultCacheLimit bounds the number of rendered blocks kept in memory.
const DefaultCacheLimit = 32

// Cache is a bounded render cache keyed by source identity and render inputs.
type Cache struct {
	mu      sync.Mutex
	limit   int
	entries map[string]Block
	order   []string
	hits    int
	misses  int
}

// NewCache constructs a bounded cache. Non-positive limits use the default.
func NewCache(limit int) *Cache {
	if limit <= 0 {
		limit = DefaultCacheLimit
	}
	return &Cache{limit: limit, entries: make(map[string]Block, limit)}
}

func cacheKey(sourceID string, mode Mode, opts Options) string {
	r, g, b, a := color.RGBA{}.RGBA()
	if opts.Background != nil {
		r, g, b, a = opts.Background.RGBA()
	}
	return fmt.Sprintf("%s|%s|%d|%d|%.4f|%.4f|%d,%d,%d,%d",
		sourceID, mode, opts.Cols, opts.Rows, opts.Cell.Width, opts.Cell.Height,
		r, g, b, a)
}

// Render returns a cached block or renders and stores one.
func (c *Cache) Render(source *Source, mode Mode, opts Options) (Block, error) {
	if c == nil {
		return Render(source, mode, opts)
	}
	resolved := mode
	if resolved == "" || resolved == ModeAuto {
		resolved = DetectMode(Capabilities{Explicit: mode, Unicode: opts.Caps.Unicode,
			TERM: opts.Caps.TERM, TermProgram: opts.Caps.TermProgram,
			KittyWindow: opts.Caps.KittyWindow, Tmux: opts.Caps.Tmux, Cell: opts.Cell})
	}
	key := cacheKey(source.ID, resolved, opts)
	c.mu.Lock()
	if block, ok := c.entries[key]; ok {
		c.hits++
		c.mu.Unlock()
		return block, nil
	}
	c.misses++
	c.mu.Unlock()

	block, err := Render(source, resolved, opts)
	if err != nil {
		return Block{}, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, exists := c.entries[key]; exists {
		return block, nil
	}
	if len(c.order) >= c.limit {
		oldest := c.order[0]
		c.order = c.order[1:]
		delete(c.entries, oldest)
	}
	c.entries[key] = block
	c.order = append(c.order, key)
	return block, nil
}

// Len reports the number of cached blocks.
func (c *Cache) Len() int {
	if c == nil {
		return 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.entries)
}

// Stats returns cache hits and misses.
func (c *Cache) Stats() (hits, misses int) {
	if c == nil {
		return 0, 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.hits, c.misses
}

// Clear drops every cached block.
func (c *Cache) Clear() {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries = make(map[string]Block, c.limit)
	c.order = nil
	c.hits = 0
	c.misses = 0
}
