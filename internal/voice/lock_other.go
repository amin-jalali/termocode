//go:build !unix

package voice

import (
	"context"
	"time"
)

// No lock files here: one engine at a time is not kept.

var lockPoll = 200 * time.Millisecond

// EngineLock is a held lock (none here).
type EngineLock struct{}

// Release frees the lock.
func (*EngineLock) Release() {}

// TryRemoteLock always succeeds here.
func TryRemoteLock(string) (*EngineLock, bool) { return &EngineLock{}, true }

// RemoteHeld is always false here.
func RemoteHeld(string) bool { return false }

// WaitMicFree is always true here.
func WaitMicFree(context.Context, string) bool { return true }

func lockMic(string) (*EngineLock, bool) { return &EngineLock{}, true }
