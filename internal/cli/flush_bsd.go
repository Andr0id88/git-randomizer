//go:build darwin || freebsd || netbsd || openbsd || dragonfly

package cli

import "golang.org/x/sys/unix"

// flushInput discards keystrokes typed (or pasted) while gitr was busy, so
// they cannot answer the next prompt. Re-setting the terminal attributes
// with TIOCSETAF is tcsetattr(TCSAFLUSH): same settings, input queue dropped.
func flushInput(fd int) error {
	t, err := unix.IoctlGetTermios(fd, unix.TIOCGETA)
	if err != nil {
		return err
	}
	return unix.IoctlSetTermios(fd, unix.TIOCSETAF, t)
}
