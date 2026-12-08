//go:build darwin && cgo

package main

/*
#cgo darwin CFLAGS: -fobjc-arc
#cgo darwin LDFLAGS: -framework ApplicationServices -framework CoreGraphics -framework AppKit -framework Foundation
#include <stdint.h>

extern void deskpeerOnDarwinRelMouseDelta(uintptr_t token, double dx, double dy);
extern void deskpeerOnDarwinRelMouseAutoUnlock(uintptr_t token);

void *deskpeer_relmouse_start(uintptr_t nativeHandle, uintptr_t token);
void deskpeer_relmouse_stop(void *handle);
*/
import "C"

import (
	"sync"
	"unsafe"
)

type darwinRelativeMouseLock struct {
	opMu         sync.Mutex
	mu           sync.Mutex
	token        uintptr
	handle       unsafe.Pointer
	onDelta      func(dx, dy float64)
	onAutoUnlock func()
}

var (
	darwinRelMu     sync.Mutex
	darwinRelSeq    uintptr
	darwinRelActive = make(map[uintptr]*darwinRelativeMouseLock)
)

func newPlatformRelativeMouseLock() relativeMouseLock {
	return &darwinRelativeMouseLock{}
}

//export deskpeerOnDarwinRelMouseDelta
func deskpeerOnDarwinRelMouseDelta(token C.uintptr_t, dx, dy C.double) {
	darwinRelMu.Lock()
	lk := darwinRelActive[uintptr(token)]
	darwinRelMu.Unlock()
	if lk == nil {
		return
	}
	lk.mu.Lock()
	fn := lk.onDelta
	lk.mu.Unlock()
	if fn != nil {
		fn(float64(dx), float64(dy))
	}
}

//export deskpeerOnDarwinRelMouseAutoUnlock
func deskpeerOnDarwinRelMouseAutoUnlock(token C.uintptr_t) {
	darwinRelMu.Lock()
	lk := darwinRelActive[uintptr(token)]
	darwinRelMu.Unlock()
	if lk == nil {
		return
	}
	lk.mu.Lock()
	fn := lk.onAutoUnlock
	lk.mu.Unlock()
	if fn != nil {
		go fn()
	}
}

func (d *darwinRelativeMouseLock) Start(nativeHandle uintptr, onDelta func(dx, dy float64), onAutoUnlock func()) error {
	if nativeHandle == 0 {
		return ErrRelativeMouseUnavailable
	}
	d.opMu.Lock()
	defer d.opMu.Unlock()
	d.mu.Lock()
	if d.handle != nil {
		d.mu.Unlock()
		return nil
	}
	darwinRelMu.Lock()
	darwinRelSeq++
	tok := darwinRelSeq
	darwinRelActive[tok] = d
	darwinRelMu.Unlock()

	d.token = tok
	d.onDelta = onDelta
	d.onAutoUnlock = onAutoUnlock
	d.mu.Unlock()

	h := C.deskpeer_relmouse_start(C.uintptr_t(nativeHandle), C.uintptr_t(tok))
	if h == nil {
		darwinRelMu.Lock()
		delete(darwinRelActive, tok)
		darwinRelMu.Unlock()
		d.mu.Lock()
		d.token = 0
		d.onDelta = nil
		d.onAutoUnlock = nil
		d.mu.Unlock()
		return ErrRelativeMouseUnavailable
	}
	d.mu.Lock()
	d.handle = h
	d.mu.Unlock()
	return nil
}

func (d *darwinRelativeMouseLock) Stop() {
	d.opMu.Lock()
	defer d.opMu.Unlock()
	d.mu.Lock()
	h := d.handle
	tok := d.token
	d.handle = nil
	d.token = 0
	d.onDelta = nil
	d.onAutoUnlock = nil
	d.mu.Unlock()

	if tok != 0 {
		darwinRelMu.Lock()
		delete(darwinRelActive, tok)
		darwinRelMu.Unlock()
	}
	if h != nil {
		C.deskpeer_relmouse_stop(h)
	}
}
