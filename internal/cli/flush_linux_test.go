package cli

import (
	"os"
	"strconv"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// openPTY returns a pseudo-terminal pair without any extra dependency.
func openPTY(t *testing.T) (master, slave *os.File) {
	t.Helper()
	m, err := os.OpenFile("/dev/ptmx", os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		t.Skipf("no pty: %v", err)
	}
	t.Cleanup(func() { m.Close() })
	fd := int(m.Fd())
	if err := unix.IoctlSetPointerInt(fd, unix.TIOCSPTLCK, 0); err != nil {
		t.Skipf("unlockpt: %v", err)
	}
	n, err := unix.IoctlGetInt(fd, unix.TIOCGPTN)
	if err != nil {
		t.Skipf("ptsname: %v", err)
	}
	s, err := os.OpenFile("/dev/pts/"+strconv.Itoa(n), os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		t.Skipf("open pts: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return m, s
}

func waitQueued(t *testing.T, fd int) {
	t.Helper()
	for i := 0; i < 200; i++ {
		if n, err := unix.IoctlGetInt(fd, unix.TIOCINQ); err == nil && n > 0 {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("typed input never reached the terminal")
}

// Keystrokes typed while the model was thinking (a second Enter, the rest
// of a pasted message) must not answer the confirm prompt.
func TestFlushInputDropsTypeAhead(t *testing.T) {
	master, slave := openPTY(t)
	if _, err := master.WriteString("\r\nand also logout\r\n"); err != nil {
		t.Fatal(err)
	}
	waitQueued(t, int(slave.Fd()))
	if err := flushInput(int(slave.Fd())); err != nil {
		t.Fatal(err)
	}
	if n, _ := unix.IoctlGetInt(int(slave.Fd()), unix.TIOCINQ); n != 0 {
		t.Errorf("%d bytes still queued after flush", n)
	}
	// Input typed after the flush still arrives.
	master.WriteString("n\n")
	waitQueued(t, int(slave.Fd()))
	buf := make([]byte, 64)
	n, err := slave.Read(buf)
	if err != nil || string(buf[:n]) != "n\n" {
		t.Errorf("read %q err=%v, want \"n\\n\"", buf[:n], err)
	}
}
