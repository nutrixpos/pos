package services

import (
	"sync"
	"sync/atomic"
)

var userRestoreCount atomic.Int32

// BeginUserRestore marks a user collection restore as in progress and returns
// a function that marks it complete. The returned function is safe to call
// multiple times.
func BeginUserRestore() func() {
	userRestoreCount.Add(1)
	var once sync.Once
	return func() {
		once.Do(func() {
			userRestoreCount.Add(-1)
		})
	}
}

// IsUserRestoreInProgress reports whether a user collection restore is active.
func IsUserRestoreInProgress() bool {
	return userRestoreCount.Load() > 0
}
