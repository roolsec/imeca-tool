//go:build !windows

package main

import "os"

func enableVirtualTerminal(_ ...*os.File) error {
	return nil
}
