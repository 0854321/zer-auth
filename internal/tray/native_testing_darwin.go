//go:build nsgotest && darwin && !ios

package tray

import (
	"errors"
	"strings"
	"time"

	"github.com/ebitengine/purego/objc"
)

// InspectForTesting reads real AppKit menu items and optionally invokes an
// item's native action. This bridge is excluded from all application builds.
func InspectForTesting(activate string) ([]string, error) {
	type result struct {
		titles []string
		err    error
	}
	answer := make(chan result, 1)
	onMain(func() {
		for _, m := range targets {
			if m.closed || m.native == 0 || m.status == 0 {
				continue
			}
			var titles []string
			count := objc.Send[int](m.native, sel("numberOfItems"))
			activated := activate == ""
			for i := 0; i < count; i++ {
				item := m.native.Send(sel("itemAtIndex:"), i)
				title := objc.Send[string](item.Send(sel("title")), sel("UTF8String"))
				titles = append(titles, title)
				if !activated && strings.Contains(title, activate) {
					m.native.Send(sel("performActionForItemAtIndex:"), i)
					activated = true
				}
			}
			if !activated {
				answer <- result{titles, errors.New("native menu item not found")}
				return
			}
			answer <- result{titles: titles}
			return
		}
		answer <- result{err: errors.New("native status item not found")}
	})
	select {
	case r := <-answer:
		return r.titles, r.err
	case <-time.After(5 * time.Second):
		return nil, errors.New("AppKit did not answer")
	}
}
