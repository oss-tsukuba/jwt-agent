//go:build !linux

package main

import "syscall"

// do not dump core that includes the passphrase
func protectMemory() error {
  return syscall.Setrlimit(syscall.RLIMIT_CORE, &syscall.Rlimit{Cur: 0, Max: 0})
}
