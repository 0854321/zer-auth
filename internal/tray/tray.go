// Package tray provides a small native menu-bar adapter on macOS.
package tray

type Entry struct {
	ID, Group, Title, Code string
	Remaining              int
}
type Actions struct {
	Copy             func(string)
	Open, Lock, Quit func()
}
type Menu interface {
	Update([]Entry, bool)
	Close()
}
