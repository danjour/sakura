package sessions

import (
	"errors"
	"fmt"

	"sakura/internal/lockutil"
)

var errSessionLockHeld = errors.New("sakura session lock held")

func (store *Store) acquireFileLock(sessionID string) (func(), error) {
	lock, err := lockutil.AcquireFileLock(store.lockPath(sessionID), lockutil.WithLegacyLockCompatibility())
	if err != nil {
		return nil, fmt.Errorf("lock sakura session: %w", err)
	}
	return func() { _ = lock.Release() }, nil
}

func tryAcquireFileLock(path string) (*lockutil.FileLock, error) {
	lock, err := lockutil.TryAcquireFileLock(path, lockutil.WithLegacyLockCompatibility())
	if err == nil {
		return lock, nil
	}
	if errors.Is(err, lockutil.ErrLockHeld) {
		return nil, fmt.Errorf("%w: %v", errSessionLockHeld, err)
	}
	return nil, fmt.Errorf("lock sakura session: %w", err)
}
