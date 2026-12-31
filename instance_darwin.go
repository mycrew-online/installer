package main

import (
	"os"
	"syscall"
)

type handle = *os.File

const errHeld = syscall.EWOULDBLOCK

func (i *instance) hold() error {
	if err := os.MkdirAll(i.dir, 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(i.file(), os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return err
	}
	i.h = f
	if err := f.Truncate(0); err != nil {
		return err
	}
	_, err = f.WriteAt([]byte(i.version+"\n"+i.url+"\n"), 0)
	return err
}

func (i *instance) release() {
	if i.h != nil {
		i.h.Close()
		i.h = nil
	}
}
