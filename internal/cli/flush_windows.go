package cli

import "golang.org/x/sys/windows"

// flushInput discards keystrokes typed (or pasted) while gitr was busy, so
// they cannot answer the next prompt.
func flushInput(fd int) error { return windows.FlushConsoleInputBuffer(windows.Handle(fd)) }
