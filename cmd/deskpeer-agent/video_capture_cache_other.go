//go:build !darwin && !windows && !linux

package main

type sessionVideoCaptureCache struct{}

func (c *sessionVideoCaptureCache) Release() {}
