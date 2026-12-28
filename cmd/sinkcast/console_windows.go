package main

import "golang.org/x/sys/windows"

// Enable cursor clearing and the high-contrast QR in the classic Windows console.
func prepareConsole() func() {
	var restores []func()
	for _, h := range []windows.Handle{windows.Stdout, windows.Stderr} {
		var mode uint32
		if windows.GetConsoleMode(h, &mode) == nil && mode&windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING == 0 {
			if windows.SetConsoleMode(h, mode|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING) == nil {
				restores = append(restores, func() { windows.SetConsoleMode(h, mode) })
			}
		}
	}
	return func() {
		for _, restore := range restores {
			restore()
		}
	}
}
