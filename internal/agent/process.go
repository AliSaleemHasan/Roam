package agent

import (
	"bytes"
	"os"
	"strings"
	"sync"
)

var defaultSafeEnvVars = []string{
	"PATH",
	"HOME",
	"TMPDIR",
	"TERM",
	"LANG",
}

func buildProcessEnv(allowlist []string) []string {
	env := make([]string, 0, len(defaultSafeEnvVars)+len(allowlist))
	seen := make(map[string]struct{}, len(defaultSafeEnvVars)+len(allowlist))

	addKey := func(key string) {
		key = strings.TrimSpace(key)
		if key == "" {
			return
		}
		if _, dup := seen[key]; dup {
			return
		}
		if val, ok := os.LookupEnv(key); ok {
			seen[key] = struct{}{}
			env = append(env, key+"="+val)
		}
	}

	for _, key := range defaultSafeEnvVars {
		addKey(key)
	}
	for _, key := range allowlist {
		addKey(key)
	}
	return env
}

type cappedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
	max int
}

func newCappedBuffer(max int) *cappedBuffer {
	return &cappedBuffer{max: max}
}

func (b *cappedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if remaining := b.max - b.buf.Len(); remaining > 0 {
		if len(p) > remaining {
			_, _ = b.buf.Write(p[:remaining])
		} else {
			_, _ = b.buf.Write(p)
		}
	}
	return len(p), nil
}

func (b *cappedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}
