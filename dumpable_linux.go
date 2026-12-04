package main

import "syscall"

// do not allow other processes of the same user to read the memory
// that includes the passphrase by ptrace(2) or /proc/PID/mem, and do
// not dump core
func protectMemory() error {
  _, _, errno := syscall.Syscall(syscall.SYS_PRCTL,
    syscall.PR_SET_DUMPABLE, 0, 0)
  if errno != 0 {
    return errno
  }
  return nil
}
