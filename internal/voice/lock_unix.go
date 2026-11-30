//go:build unix

package voice

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// One engine at a time (the GPU holds one speech model, the laptop has
// one "hi termo"): two lock files beside voice.json, flock(2), so they
// work across the UI process and every web gateway of the laptop, and
// end with the process that held them.
//
//   - voice-remote.lock: a device's stream holds it (one per laptop).
//   - voice-mic.lock: the laptop's own listen program holds it while it
//     runs. It stops when a stream takes the remote lock and starts
//     again when the lock is free; the stream waits for the mic lock to
//     be free before it starts its own program.
const (
	remoteLockName = "voice-remote.lock"
	micLockName    = "voice-mic.lock"
)

// lockPoll is how often the turns are checked.
var lockPoll = 200 * time.Millisecond

// EngineLock is a held lock file.
type EngineLock struct{ f *os.File }

// tryLock takes dir/name; busy: someone holds it; err: the file cannot
// be made or opened (then there are no turns).
func tryLock(dir, name string, how int) (l *EngineLock, busy bool, err error) {
	if dir == "" {
		return &EngineLock{}, false, nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, false, err
	}
	f, err := os.OpenFile(filepath.Join(dir, name), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, false, err
	}
	if err := syscall.Flock(int(f.Fd()), how|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, true, nil
		}
		return nil, false, err
	}
	return &EngineLock{f: f}, false, nil
}

// Release frees the lock.
func (l *EngineLock) Release() {
	if l == nil || l.f == nil {
		return
	}
	_ = syscall.Flock(int(l.f.Fd()), syscall.LOCK_UN)
	_ = l.f.Close()
	l.f = nil
}

// held reports whether someone holds dir/name. It looks with a shared
// lock for an instant; a file it cannot open is not held.
func held(dir, name string) bool {
	l, busy, err := tryLock(dir, name, syscall.LOCK_SH)
	if err != nil || busy {
		return busy
	}
	l.Release()
	return false
}

// takeLock takes dir/name, trying a few times while only a look holds
// it; busy: someone really holds it.
func takeLock(dir, name string) (l *EngineLock, busy bool, err error) {
	for i := 0; ; i++ {
		l, busy, err = tryLock(dir, name, syscall.LOCK_EX)
		if !busy || i == 9 {
			return l, busy, err
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// TryRemoteLock takes the laptop's one device stream; false: another
// device streams. A few tries: the laptop's check holds it for an
// instant.
func TryRemoteLock(dir string) (*EngineLock, bool) {
	l, busy, err := takeLock(dir, remoteLockName)
	if err != nil {
		return &EngineLock{}, true // no lock file here: no cap either
	}
	return l, !busy
}

// RemoteHeld reports whether a device streams now.
func RemoteHeld(dir string) bool { return held(dir, remoteLockName) }

// WaitMicFree waits until the laptop's own listen program has stopped
// (call it with the remote lock held); false when ctx ended first.
func WaitMicFree(ctx context.Context, dir string) bool {
	for {
		if !held(dir, micLockName) {
			return true
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(lockPoll / 4):
		}
	}
}

// lockMic takes the laptop's mic turn; false: a stream has it (or the
// lock cannot be made: then no turns).
func lockMic(dir string) (*EngineLock, bool) {
	if RemoteHeld(dir) {
		return nil, false
	}
	l, busy, err := takeLock(dir, micLockName)
	if busy || err != nil {
		return &EngineLock{}, true // another laptop window has it, or no file: no turns
	}
	return l, true
}
