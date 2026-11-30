package tooling

import (
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"
)

const binaryCacheTTL = 10 * time.Second

type cachedBin struct {
	path      string
	checkedAt time.Time
}

type binaryResolver struct {
	mu    sync.RWMutex
	cache map[string]cachedBin
}

var defaultResolver = &binaryResolver{
	cache: make(map[string]cachedBin),
}

// resolveBinary locates binName in customPath, local node_modules/.bin (walking up from docDir),
// or system PATH. Results are cached briefly to avoid repeated stat/LookPath calls.
func (r *binaryResolver) resolveBinary(binName, docDir, customPath string) string {
	if customPath != "" {
		if st, err := os.Stat(customPath); err == nil && !st.IsDir() {
			return customPath
		}
		return ""
	}

	key := binName + "|" + docDir
	now := time.Now()
	r.mu.RLock()
	if c, ok := r.cache[key]; ok && now.Sub(c.checkedAt) < binaryCacheTTL {
		r.mu.RUnlock()
		return c.path
	}
	r.mu.RUnlock()

	found := ""
	if docDir != "" {
		dir := filepath.Clean(docDir)
		for {
			candidate := filepath.Join(dir, "node_modules", ".bin", binName)
			if st, err := os.Stat(candidate); err == nil && !st.IsDir() {
				found = candidate
				break
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	if found == "" {
		if p, err := exec.LookPath(binName); err == nil {
			found = p
		}
	}

	r.mu.Lock()
	r.cache[key] = cachedBin{path: found, checkedAt: now}
	r.mu.Unlock()
	return found
}

// InvalidateBinaryCache clears cached binary lookups (e.g., after an execution error).
func InvalidateBinaryCache() {
	defaultResolver.mu.Lock()
	clear(defaultResolver.cache)
	defaultResolver.mu.Unlock()
}
