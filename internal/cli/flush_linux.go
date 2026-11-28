package cli

import "golang.org/x/sys/unix"

// flushInput discards keystrokes typed (or pasted) while gitr was busy, so
// they cannot answer the next prompt. tcflush(fd, TCIFLUSH).
func flushInput(fd int) error { return unix.IoctlSetInt(fd, unix.TCFLSH, unix.TCIFLUSH) }
