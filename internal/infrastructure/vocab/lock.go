package vocabfs

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/wixregiga/arclint/internal/domain/vocab"
)

var (
	processLocksMu sync.Mutex
	processLocks   = map[string]*sync.Mutex{}
)

// WithRecordingLock serializes access to a DomainRecording across goroutines
// and OS processes using an advisory lock file in the system temp directory.
func WithRecordingLock(root string, recording vocab.DomainRecording, fn func() error) (returnErr error) {
	resolved, err := ResolveRecording(root, recording)
	if err != nil {
		return fmt.Errorf("resolve domain recording: %w", err)
	}
	mu := processLockFor(resolved)
	mu.Lock()
	defer mu.Unlock()
	sum := sha256.Sum256([]byte(resolved))
	lockPath := filepath.Join(os.TempDir(), "arclint-domain-"+hex.EncodeToString(sum[:16])+".lock")
	file, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return fmt.Errorf("open recording lock %s: %w", lockPath, err)
	}
	defer func() { returnErr = errors.Join(returnErr, file.Close()) }()
	unlock, err := lockFile(file)
	if err != nil {
		return fmt.Errorf("lock recording %s: %w", recording.Path(), err)
	}
	defer func() { returnErr = errors.Join(returnErr, unlock()) }()
	return fn()
}

func processLockFor(resolved string) *sync.Mutex {
	processLocksMu.Lock()
	defer processLocksMu.Unlock()
	if mu, ok := processLocks[resolved]; ok {
		return mu
	}
	mu := &sync.Mutex{}
	processLocks[resolved] = mu
	return mu
}
