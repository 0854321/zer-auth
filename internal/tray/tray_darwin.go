//go:build darwin && !ios

package tray

import (
	"fmt"
	"strings"
	"sync"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

type menu struct {
	actions                Actions
	status, target, native objc.ID
	items                  []objc.ID
	ids                    []string
	groups                 []string
	locked                 bool
	closed                 bool
}

var (
	initOnce        sync.Once
	initErr         error
	dispatch        func(uintptr, uintptr, uintptr)
	mainQueue, work uintptr
	queueMu         sync.Mutex
	queue           []func()
	targetClass     objc.Class
	targets         = map[objc.ID]*menu{}
)

func sel(s string) objc.SEL { return objc.RegisterName(s) }
func ns(s string) objc.ID {
	return objc.ID(objc.GetClass("NSString")).Send(sel("stringWithUTF8String:"), s)
}

func New(a Actions) (Menu, error) {
	initOnce.Do(func() {
		lib, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			initErr = err
			return
		}
		purego.RegisterLibFunc(&dispatch, lib, "dispatch_async_f")
		mainQueue, initErr = purego.Dlsym(lib, "_dispatch_main_q")
		if initErr != nil {
			return
		}
		work = purego.NewCallback(func(uintptr) {
			queueMu.Lock()
			jobs := queue
			queue = nil
			queueMu.Unlock()
			pool := objc.ID(objc.GetClass("NSAutoreleasePool")).Send(sel("new"))
			defer pool.Send(sel("drain"))
			for _, fn := range jobs {
				fn()
			}
		})
	})
	if initErr != nil {
		return nil, initErr
	}
	m := &menu{actions: a}
	onMain(func() {
		if targetClass == 0 {
			var err error
			targetClass, err = objc.RegisterClass("ZerAuthTrayTarget", objc.GetClass("NSObject"), nil, nil,
				[]objc.MethodDef{{Cmd: sel("zerAuthSelected:"), Fn: choose}})
			if err != nil {
				panic(err)
			}
		}
		m.target = objc.ID(targetClass).Send(sel("new"))
		targets[m.target] = m
		bar := objc.ID(objc.GetClass("NSStatusBar")).Send(sel("systemStatusBar"))
		m.status = bar.Send(sel("statusItemWithLength:"), float64(-1))
		m.status.Send(sel("retain"))
		button := m.status.Send(sel("button"))
		image := objc.ID(objc.GetClass("NSImage")).Send(sel("imageWithSystemSymbolName:accessibilityDescription:"), ns("key.horizontal"), ns("ZerAuth 验证码"))
		if image != 0 {
			image.Send(sel("setTemplate:"), true)
			button.Send(sel("setImage:"), image)
		} else {
			button.Send(sel("setTitle:"), ns("ZA"))
		}
		button.Send(sel("setToolTip:"), ns("ZerAuth · 点击查看验证码"))
	})
	return m, nil
}

func onMain(fn func()) {
	queueMu.Lock()
	queue = append(queue, fn)
	first := len(queue) == 1
	queueMu.Unlock()
	if first {
		dispatch(mainQueue, 0, work)
	}
}

func (m *menu) item(title string, tag int, enabled bool) objc.ID {
	i := objc.ID(objc.GetClass("NSMenuItem")).Send(sel("alloc")).Send(sel("initWithTitle:action:keyEquivalent:"), ns(title), sel("zerAuthSelected:"), ns(""))
	i.Send(sel("setTarget:"), m.target)
	i.Send(sel("setTag:"), tag)
	i.Send(sel("setEnabled:"), enabled)
	m.native.Send(sel("addItem:"), i)
	i.Send(sel("release"))
	return i
}

func (m *menu) separator() {
	m.native.Send(sel("addItem:"), objc.ID(objc.GetClass("NSMenuItem")).Send(sel("separatorItem")))
}

func (m *menu) Update(entries []Entry, locked bool) {
	onMain(func() {
		if m.closed {
			return
		}
		same := m.native != 0 && locked == m.locked && len(entries) == len(m.ids)
		if same {
			for i, e := range entries {
				if m.ids[i] != e.ID || m.groups[i] != e.Group {
					same = false
					break
				}
			}
		}
		if !same {
			old := m.native
			if old != 0 {
				old.Send(sel("cancelTrackingWithoutAnimation"))
			}
			m.native = objc.ID(objc.GetClass("NSMenu")).Send(sel("new"))
			m.native.Send(sel("setAutoenablesItems:"), false)
			m.items, m.ids, m.groups, m.locked = nil, nil, nil, locked
			m.item("ZerAuth", 0, false)
			m.separator()
			if locked {
				m.item("已锁定 · 打开解锁", -1, true)
			} else if len(entries) == 0 {
				m.item("暂无账号", -1, true)
			}
			for i, e := range entries {
				if i == 0 || entries[i-1].Group != e.Group {
					if i > 0 {
						m.separator()
					}
					if e.Group != "" {
						m.item(e.Group, 0, false)
					}
				}
				m.items = append(m.items, m.item(entryTitle(e), i+1, true))
				m.ids = append(m.ids, e.ID)
				m.groups = append(m.groups, e.Group)
			}
			m.separator()
			m.item("打开 ZerAuth", -1, true)
			if !locked {
				m.item("锁定保险库", -2, true)
			}
			m.item("退出 ZerAuth", -3, true)
			m.status.Send(sel("setMenu:"), m.native)
			if old != 0 {
				old.Send(sel("release"))
			}
		} else {
			for i, e := range entries {
				m.items[i].Send(sel("setTitle:"), ns(entryTitle(e)))
			}
		}
	})
}

func entryTitle(e Entry) string {
	// Keep long identifiers from stretching the system menu across the screen.
	title := []rune(strings.ReplaceAll(e.Title, "\n", " "))
	if len(title) > 44 {
		title = append(title[:43], '…')
	}
	return fmt.Sprintf("%s    %s   · %ds", string(title), e.Code, e.Remaining)
}

func choose(self objc.ID, _ objc.SEL, sender objc.ID) {
	m := targets[self]
	if m == nil || m.closed {
		return
	}
	tag := objc.Send[int](sender, sel("tag"))
	switch {
	case tag == -1:
		m.actions.Open()
	case tag == -2:
		m.actions.Lock()
	case tag == -3:
		m.actions.Quit()
	case tag > 0 && tag <= len(m.ids):
		m.actions.Copy(m.ids[tag-1])
	}
}

func (m *menu) Close() {
	onMain(func() {
		if m.closed {
			return
		}
		m.closed = true
		delete(targets, m.target)
		objc.ID(objc.GetClass("NSStatusBar")).Send(sel("systemStatusBar")).Send(sel("removeStatusItem:"), m.status)
		m.status.Send(sel("release"))
		m.native.Send(sel("release"))
		m.target.Send(sel("release"))
	})
}
