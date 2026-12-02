//go:build darwin && cgo

package privacycurtain

/*
#cgo LDFLAGS: -framework CoreGraphics -framework CoreFoundation
#include <CoreGraphics/CoreGraphics.h>
#include <CoreFoundation/CoreFoundation.h>
#include <unistd.h>
#include <stdlib.h>
#include <stdint.h>
#include <pthread.h>

extern void deskpeerDarwinCurtainEscape(uint64_t handleID);

typedef struct {
	uint64_t handleID;
	CFMachPortRef tap;
	CFRunLoopSourceRef source;
	CFRunLoopRef runLoop;
	pthread_mutex_t mu;
	pthread_cond_t cond;
	int started;
	int failed;
	int stopped;
} DeskPeerDarwinEscapeWatch;

static CGEventRef deskpeer_curtain_event_tap_cb(CGEventTapProxy proxy, CGEventType type, CGEventRef event, void *refcon) {
	DeskPeerDarwinEscapeWatch *w = (DeskPeerDarwinEscapeWatch *)refcon;
	if (w == NULL) {
		return event;
	}
	if (type == kCGEventTapDisabledByTimeout || type == kCGEventTapDisabledByUserInput) {
		if (w->tap != NULL) {
			CGEventTapEnable(w->tap, true);
		}
		return event;
	}
	if (type != kCGEventKeyDown || event == NULL) {
		return event;
	}
	// Ignore synthetic input injected by this process (including remote Ctrl+Alt+P).
	if (CGEventGetIntegerValueField(event, kCGEventSourceUnixProcessID) == (int64_t)getpid()) {
		return event;
	}
	int64_t keycode = CGEventGetIntegerValueField(event, kCGKeyboardEventKeycode);
	CGEventFlags flags = CGEventGetFlags(event);
	const CGEventFlags required = kCGEventFlagMaskControl | kCGEventFlagMaskAlternate;
	if (keycode == 35 && (flags & required) == required && (flags & kCGEventFlagMaskCommand) == 0) {
		deskpeerDarwinCurtainEscape(w->handleID);
	}
	return event;
}

static void *deskpeer_escape_watch_thread(void *arg) {
	DeskPeerDarwinEscapeWatch *w = (DeskPeerDarwinEscapeWatch *)arg;
	CFMachPortRef tap = CGEventTapCreate(
		kCGSessionEventTap,
		kCGHeadInsertEventTap,
		kCGEventTapOptionListenOnly,
		CGEventMaskBit(kCGEventKeyDown),
		deskpeer_curtain_event_tap_cb,
		w
	);
	if (tap == NULL) {
		pthread_mutex_lock(&w->mu);
		w->failed = 1;
		w->started = 1;
		pthread_cond_signal(&w->cond);
		pthread_mutex_unlock(&w->mu);
		return NULL;
	}
	CFRunLoopSourceRef source = CFMachPortCreateRunLoopSource(kCFAllocatorDefault, tap, 0);
	if (source == NULL) {
		CFMachPortInvalidate(tap);
		CFRelease(tap);
		pthread_mutex_lock(&w->mu);
		w->failed = 1;
		w->started = 1;
		pthread_cond_signal(&w->cond);
		pthread_mutex_unlock(&w->mu);
		return NULL;
	}
	CFRunLoopRef rl = CFRunLoopGetCurrent();
	CFRetain(rl);
	CFRunLoopAddSource(rl, source, kCFRunLoopCommonModes);
	CGEventTapEnable(tap, true);

	pthread_mutex_lock(&w->mu);
	w->tap = tap;
	w->source = source;
	w->runLoop = rl;
	w->started = 1;
	int shouldStop = w->stopped;
	pthread_cond_signal(&w->cond);
	pthread_mutex_unlock(&w->mu);

	if (!shouldStop) {
		CFRunLoopRun();
	}

	CGEventTapEnable(tap, false);
	CFRunLoopRemoveSource(rl, source, kCFRunLoopCommonModes);
	CFMachPortInvalidate(tap);
	CFRelease(source);
	CFRelease(tap);
	CFRelease(rl);
	return NULL;
}

static void deskpeer_start_escape_watch(uint64_t handleID, DeskPeerDarwinEscapeWatch **outWatch, pthread_t *outThread) {
	*outWatch = NULL;
	DeskPeerDarwinEscapeWatch *w = (DeskPeerDarwinEscapeWatch *)calloc(1, sizeof(DeskPeerDarwinEscapeWatch));
	if (w == NULL) {
		return;
	}
	w->handleID = handleID;
	pthread_mutex_init(&w->mu, NULL);
	pthread_cond_init(&w->cond, NULL);

	pthread_t tid;
	if (pthread_create(&tid, NULL, deskpeer_escape_watch_thread, w) != 0) {
		pthread_cond_destroy(&w->cond);
		pthread_mutex_destroy(&w->mu);
		free(w);
		return;
	}

	pthread_mutex_lock(&w->mu);
	while (!w->started) {
		pthread_cond_wait(&w->cond, &w->mu);
	}
	int failed = w->failed;
	pthread_mutex_unlock(&w->mu);

	if (failed) {
		pthread_join(tid, NULL);
		pthread_cond_destroy(&w->cond);
		pthread_mutex_destroy(&w->mu);
		free(w);
		return;
	}
	*outWatch = w;
	*outThread = tid;
}

static void deskpeer_stop_escape_watch(DeskPeerDarwinEscapeWatch *w, pthread_t tid) {
	if (w == NULL) {
		return;
	}
	pthread_mutex_lock(&w->mu);
	w->stopped = 1;
	CFRunLoopRef rl = w->runLoop;
	if (rl != NULL) {
		CFRunLoopStop(rl);
	}
	pthread_mutex_unlock(&w->mu);

	pthread_join(tid, NULL);
	pthread_cond_destroy(&w->cond);
	pthread_mutex_destroy(&w->mu);
	free(w);
}
*/
import "C"

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"
)

func Supported() bool {
	return true
}

func New() Controller {
	return newGammaController(newDarwinGammaBackend(), 1200*time.Millisecond)
}

type darwinGammaTable struct {
	r []C.CGGammaValue
	g []C.CGGammaValue
	b []C.CGGammaValue
}

type darwinGammaBackend struct {
	saved       map[C.CGDirectDisplayID]darwinGammaTable
	usedFormula bool
}

func newDarwinGammaBackend() *darwinGammaBackend {
	return &darwinGammaBackend{
		saved: make(map[C.CGDirectDisplayID]darwinGammaTable),
	}
}

func isAllZeroGamma(r, g, b []C.CGGammaValue) bool {
	for _, vals := range [][]C.CGGammaValue{r, g, b} {
		for _, v := range vals {
			if v > 0.001 {
				return false
			}
		}
	}
	return true
}

func (b *darwinGammaBackend) ApplyBlackout() error {
	var count C.uint32_t
	if errCode := C.CGGetActiveDisplayList(0, nil, &count); errCode != C.kCGErrorSuccess {
		return fmt.Errorf("CGGetActiveDisplayList(count) failed: %d", int(errCode))
	}
	if count == 0 {
		return errors.New("no active macOS displays found")
	}
	displays := make([]C.CGDirectDisplayID, int(count))
	if errCode := C.CGGetActiveDisplayList(count, &displays[0], &count); errCode != C.kCGErrorSuccess {
		return fmt.Errorf("CGGetActiveDisplayList failed: %d", int(errCode))
	}
	if count == 0 {
		return errors.New("no active macOS displays found")
	}

	appliedCount := 0
	for _, id := range displays[:int(count)] {
		capSize := uint32(C.CGDisplayGammaTableCapacity(id))
		if capSize == 0 {
			capSize = 256
		}
		if _, exists := b.saved[id]; !exists {
			r := make([]C.CGGammaValue, capSize)
			g := make([]C.CGGammaValue, capSize)
			bl := make([]C.CGGammaValue, capSize)
			var sampleCount C.uint32_t
			if rc := C.CGGetDisplayTransferByTable(id, C.uint32_t(capSize), &r[0], &g[0], &bl[0], &sampleCount); rc == C.kCGErrorSuccess && sampleCount > 0 {
				n := int(sampleCount)
				if isAllZeroGamma(r[:n], g[:n], bl[:n]) {
					b.usedFormula = true
				} else {
					b.saved[id] = darwinGammaTable{
						r: append([]C.CGGammaValue(nil), r[:n]...),
						g: append([]C.CGGammaValue(nil), g[:n]...),
						b: append([]C.CGGammaValue(nil), bl[:n]...),
					}
				}
			} else {
				b.usedFormula = true
			}
		}

		tableLen := capSize
		if orig, exists := b.saved[id]; exists && len(orig.r) > 0 {
			tableLen = uint32(len(orig.r))
		}
		zeros := make([]C.CGGammaValue, tableLen)
		if rc := C.CGSetDisplayTransferByTable(id, C.uint32_t(tableLen), &zeros[0], &zeros[0], &zeros[0]); rc == C.kCGErrorSuccess {
			appliedCount++
			continue
		}
		if rc := C.CGSetDisplayTransferByFormula(id, 0, 0.0001, 1, 0, 0.0001, 1, 0, 0.0001, 1); rc == C.kCGErrorSuccess {
			b.usedFormula = true
			appliedCount++
		}
	}

	if appliedCount == 0 {
		return errors.New("no active macOS display accepted gamma blackout")
	}
	return nil
}

func (b *darwinGammaBackend) Restore() {
	anyFailed := b.usedFormula || len(b.saved) == 0
	for id, tbl := range b.saved {
		if len(tbl.r) == 0 {
			anyFailed = true
			continue
		}
		rc := C.CGSetDisplayTransferByTable(id, C.uint32_t(len(tbl.r)), &tbl.r[0], &tbl.g[0], &tbl.b[0])
		if rc != C.kCGErrorSuccess {
			anyFailed = true
		}
	}
	if anyFailed {
		C.CGDisplayRestoreColorSyncSettings()
	}
	b.usedFormula = false
	clear(b.saved)
}

var (
	darwinEscapeSeq   atomic.Uint64
	darwinEscapeMu    sync.Mutex
	darwinEscapeFuncs = make(map[uint64]func())
)

//export deskpeerDarwinCurtainEscape
func deskpeerDarwinCurtainEscape(handleID C.uint64_t) {
	id := uint64(handleID)
	darwinEscapeMu.Lock()
	fn := darwinEscapeFuncs[id]
	if fn != nil {
		delete(darwinEscapeFuncs, id)
	}
	darwinEscapeMu.Unlock()
	if fn != nil {
		go fn()
	}
}

func (b *darwinGammaBackend) StartEscapeWatch(onEscape func()) func() {
	if onEscape == nil {
		return func() {}
	}
	id := darwinEscapeSeq.Add(1)
	var once sync.Once
	cb := func() {
		once.Do(onEscape)
	}
	darwinEscapeMu.Lock()
	darwinEscapeFuncs[id] = cb
	darwinEscapeMu.Unlock()

	var watch *C.DeskPeerDarwinEscapeWatch
	var tid C.pthread_t
	C.deskpeer_start_escape_watch(C.uint64_t(id), &watch, &tid)
	if watch == nil {
		darwinEscapeMu.Lock()
		delete(darwinEscapeFuncs, id)
		darwinEscapeMu.Unlock()
		return func() {}
	}

	var stopOnce sync.Once
	return func() {
		stopOnce.Do(func() {
			darwinEscapeMu.Lock()
			delete(darwinEscapeFuncs, id)
			darwinEscapeMu.Unlock()
			C.deskpeer_stop_escape_watch(watch, tid)
		})
	}
}
