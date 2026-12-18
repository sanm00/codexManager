package cxm

import (
	"errors"
	"os"
	"syscall"
)

type fileLock struct{ f *os.File }

func lock(path string, nonblock bool) (*fileLock, error) {
	f, e := os.OpenFile(path, os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0600)
	if e != nil {
		return nil, e
	}
	if e = private(path, false); e != nil {
		f.Close()
		return nil, e
	}
	op := syscall.LOCK_EX
	if nonblock {
		op |= syscall.LOCK_NB
	}
	for {
		e = syscall.Flock(int(f.Fd()), op)
		if !errors.Is(e, syscall.EINTR) {
			break
		}
	}
	if e != nil {
		f.Close()
		return nil, e
	}
	return &fileLock{f: f}, nil
}
func (l *fileLock) close() { l.f.Close() }
func busy(e error) bool    { return errors.Is(e, syscall.EWOULDBLOCK) || errors.Is(e, syscall.EAGAIN) }
func (s Store) transaction(fn func() error) error {
	if e := s.prepare(); e != nil {
		return e
	}
	l, e := lock(s.runtime()+"/registry.lock", false)
	if e != nil {
		return e
	}
	defer l.close()
	return fn()
}
