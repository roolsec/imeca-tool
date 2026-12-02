//go:build windows

package main

import (
	"errors"
	"os"
	"syscall"
)

func enableVirtualTerminal(files ...*os.File) (err error) {
	const (
		enableProcessedOutput           uint32        = 0x0001
		enableVirtualTerminalProcessing uint32        = 0x0004
		errInvalidParameter             syscall.Errno = 87
	)

	var (
		dll     *syscall.DLL
		setMode *syscall.Proc
		errs    []error
	)
	defer func() {
		if dll != nil {
			if errRelease := dll.Release(); errRelease != nil {
				err = errors.Join(err, errRelease)
			}
		}
	}()

	for _, f := range files {
		if f == nil {
			continue
		}
		rawConn, errConn := f.SyscallConn()
		if errConn != nil {
			continue
		}

		var findErr error
		if errCtrl := rawConn.Control(func(fd uintptr) {
			var mode uint32
			handle := syscall.Handle(fd)
			if errMode := syscall.GetConsoleMode(handle, &mode); errMode != nil {
				return
			}
			desired := mode | enableProcessedOutput | enableVirtualTerminalProcessing
			if desired == mode {
				return
			}
			if setMode == nil {
				loadedDLL, proc, errLoad := loadSetConsoleMode()
				if errLoad != nil {
					findErr = errLoad
					return
				}
				dll = loadedDLL
				setMode = proc
			}
			// Older Windows consoles lack ENABLE_VIRTUAL_TERMINAL_PROCESSING and return ERROR_INVALID_PARAMETER (87).
			if ok, _, errCall := setMode.Call(uintptr(handle), uintptr(desired)); ok == 0 && !errors.Is(errCall, errInvalidParameter) {
				errs = append(errs, errCall)
			}
		}); errCtrl != nil {
			continue
		}
		if findErr != nil {
			return findErr
		}
	}

	return errors.Join(errs...)
}

func loadSetConsoleMode() (*syscall.DLL, *syscall.Proc, error) {
	dll, err := syscall.LoadDLL("kernel32.dll")
	if err != nil {
		return nil, nil, err
	}
	proc, err := dll.FindProc("SetConsoleMode")
	if err != nil {
		if errRel := dll.Release(); errRel != nil {
			return nil, nil, errors.Join(err, errRel)
		}
		return nil, nil, err
	}
	return dll, proc, nil
}
