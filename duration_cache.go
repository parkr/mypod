package mypod

import (
	"context"
	"os"
	"sync"
	"time"
)

// ffprobeTimeout is how long to wait for one episode's duration.
const ffprobeTimeout = 10 * time.Second

// durationCache remembers each episode's duration until its file changes, so
// that a feed request only runs ffprobe on new episodes.
type durationCache struct {
	// Held while ffprobe runs, so simultaneous requests share one run per
	// episode instead of each starting their own.
	mu      sync.Mutex
	entries map[string]durationEntry
	read    func(ctx context.Context, filePath string) (time.Duration, error)
}

type durationEntry struct {
	size     int64
	modTime  time.Time
	duration time.Duration
	err      error
}

func newDurationCache() *durationCache {
	return &durationCache{entries: map[string]durationEntry{}, read: readDuration}
}

func (c *durationCache) get(filePath string, info os.FileInfo) (time.Duration, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if e, ok := c.entries[filePath]; ok && e.size == info.Size() && e.modTime.Equal(info.ModTime()) {
		return e.duration, e.err
	}

	ctx, cancel := context.WithTimeout(context.Background(), ffprobeTimeout)
	defer cancel()
	duration, err := c.read(ctx, filePath)
	// Remember failures too: a file ffprobe can't read stays that way until it
	// changes. A timeout is worth retrying.
	if ctx.Err() == nil {
		c.entries[filePath] = durationEntry{info.Size(), info.ModTime(), duration, err}
	}
	return duration, err
}
