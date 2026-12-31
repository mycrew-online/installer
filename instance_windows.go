package main

import (
	"os"
	"syscall"
)

type handle = syscall.Handle

// errHeld is Windows' ERROR_SHARING_VIOLATION.
const errHeld = syscall.Errno(32)

func (i *instance) hold() error {
	if err := os.MkdirAll(i.dir, 0o755); err != nil {
		return err
	}
	name, err := syscall.UTF16PtrFromString(i.file())
	if err != nil {
		return err
	}
	// Others may read it, and that is all.
	h, err := syscall.CreateFile(name, syscall.GENERIC_READ|syscall.GENERIC_WRITE, syscall.FILE_SHARE_READ, nil, syscall.CREATE_ALWAYS, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return err
	}
	i.h = h
	_, err = syscall.Write(h, []byte(i.version+"\n"+i.url+"\n"))
	return err
}

func (i *instance) release() {
	if i.h != 0 {
		syscall.CloseHandle(i.h)
		i.h = 0
	}
}
