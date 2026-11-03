//go:build !darwin || ios

package tray

type noop struct{}

func New(Actions) (Menu, error)   { return noop{}, nil }
func (noop) Update([]Entry, bool) {}
func (noop) Close()               {}
