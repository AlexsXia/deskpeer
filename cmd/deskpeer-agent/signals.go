package main

import (
	"os"
	"os/signal"
	"sync"
)

func (a *agent) installShutdownCleanupForSignals(sigs ...os.Signal) func() {
	if a == nil || len(sigs) == 0 {
		return func() {}
	}
	ch := make(chan os.Signal, 2)
	done := make(chan struct{})
	signal.Notify(ch, sigs...)

	go func() {
		select {
		case sig := <-ch:
			if a.log != nil {
				a.log.Info("shutdown signal received, restoring privacy curtain", "signal", sig.String())
			}
			a.mu.Lock()
			current := a.current
			a.mu.Unlock()
			if current != nil {
				current.close()
			}
			a.closePrivacyCurtain()
			os.Exit(0)
		case <-done:
		}
	}()

	var once sync.Once
	return func() {
		once.Do(func() {
			signal.Stop(ch)
			close(done)
		})
	}
}
