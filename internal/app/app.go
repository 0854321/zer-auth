// Package app owns the shared macOS/Android application and its reactive UI.
package app

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"path/filepath"
	"slices"
	"time"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
	"github.com/oneo-me/nsgo/core"
	"github.com/oneo-me/nsgo/desktop"

	"zer-auth/internal/otp"
	"zer-auth/internal/tray"
	"zer-auth/internal/vault"
)

type Config struct {
	DataDir     string
	DisableTray bool
}

type state struct {
	cx                                                         *core.Scope
	path                                                       string
	store                                                      *vault.Vault
	tray                                                       tray.Menu
	locked, exists, busy                                       *core.Signal[bool]
	navigationBusy                                             *core.Signal[bool]
	page, message, notice, search, password, confirm, category *core.Signal[string]
	accounts                                                   *core.Signal[[]otp.Account]
	now                                                        *core.Signal[time.Time]
	session                                                    uint64
	clipboardSeq                                               uint64
	noticeExpires                                              *core.Signal[time.Time]
	fatal                                                      string
	editing                                                    *otp.Account
}

func Root(cfg Config) func(*core.Scope) core.Node {
	return func(cx *core.Scope) core.Node {
		dir := cfg.DataDir
		if dir == "" {
			dir = cx.DataDir()
		}
		s := &state{cx: cx, path: filepath.Join(dir, "accounts.vault"),
			locked: core.NewSignal(cx, true), exists: core.NewSignal(cx, false), busy: core.NewSignal(cx, false),
			page: core.NewSignal(cx, "list"), message: core.NewSignal(cx, ""), notice: core.NewSignal(cx, ""),
			search: core.NewSignal(cx, ""), password: core.NewSignal(cx, ""), confirm: core.NewSignal(cx, ""),
			navigationBusy: core.NewSignal(cx, false),
			category:       core.NewSignal(cx, ""), noticeExpires: core.NewSignal(cx, time.Time{}),
			accounts: core.NewSignalFunc(cx, []otp.Account{}, nil), now: core.NewSignal(cx, cx.Now())}
		if dir == "" {
			s.fatal = "无法找到应用数据目录，请使用打包后的应用运行。"
		} else {
			exists, err := vault.Exists(s.path)
			if err != nil {
				s.fatal = "无法读取保险库：" + err.Error()
			}
			s.exists.Set(exists)
		}
		if !cfg.DisableTray {
			t, err := tray.New(tray.Actions{
				Copy: func(id string) { cx.Post(func() { s.copy(id) }) },
				Open: func() { cx.Post(func() { desktop.OrderFront(cx) }) },
				Lock: func() { cx.Post(s.lock) }, Quit: func() { cx.Post(cx.Quit) },
			})
			if err != nil {
				s.notice.Set("菜单栏初始化失败：" + err.Error())
			} else {
				s.tray = t
			}
		}
		cx.Cleanup(func() {
			if s.store != nil {
				s.store.Close()
			}
			if s.tray != nil {
				s.tray.Close()
			}
		})
		cx.Effect(s.updateTray)
		// This effect belongs to the app, not the form that triggers a notice.
		cx.Effect(func() {
			expires := s.noticeExpires.Get()
			if expires.IsZero() {
				return
			}
			cx.AfterFunc(expires.Sub(cx.Now()), func() { s.notice.Set("") })
		})
		// One clock-driven goroutine avoids accumulating timer cleanup handlers.
		ctx := cx.Context()
		go func() {
			ticker := time.NewTicker(time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					cx.Post(func() {
						s.now.Set(cx.Now())
					})
				}
			}
		}()
		cx.OnKey("mod+l", s.lock)
		cx.OnKey("mod+n", func() {
			if !s.locked.GetUntracked() {
				s.addPage()
			}
		})
		cx.OnBackPress(func() bool {
			if s.page.GetUntracked() == "add" {
				s.closeForm()
				return true
			}
			return s.navigationBusy.GetUntracked()
		})
		return core.View{TestID: "app-root", Style: fillViewport.Merge(core.Style{Background: bg, Color: ink, PaddingEnv: core.EnvEdges{Top: core.EnvSafeArea, Bottom: core.EnvSafeArea}}), Children: []core.Node{
			core.Show{When: s.locked.Get, Then: s.lockScreen, Else: s.pages},
		}, StyleFunc: adaptiveStyle(cx, core.Style{Background: bg, Color: ink}, nil),
		}
	}
}

func (s *state) unlock() {
	if s.busy.GetUntracked() || s.fatal != "" {
		return
	}
	pw := s.password.GetUntracked()
	create := !s.exists.GetUntracked()
	if create && pw != s.confirm.GetUntracked() {
		s.message.Set("两次输入的密码不一致")
		return
	}
	if pw == "" {
		s.message.Set("请输入主密码")
		return
	}
	s.busy.Set(true)
	s.message.Set("")
	ctx := s.cx.Context()
	go func() {
		var v *vault.Vault
		var err error
		if create {
			v, err = vault.Create(s.path, pw)
		} else {
			v, err = vault.Open(s.path, pw)
		}
		if ctx.Err() != nil {
			if v != nil {
				v.Close()
			}
			return
		}
		s.cx.Post(func() {
			s.busy.Set(false)
			if err != nil {
				s.message.Set(err.Error())
				return
			}
			s.store = v
			s.exists.Set(true)
			s.accounts.Set(v.Accounts())
			s.password.Set("")
			s.confirm.Set("")
			s.locked.Set(false)
			s.cx.DismissKeyboard()
		})
	}()
}

func (s *state) lock() {
	if s.locked.GetUntracked() {
		return
	}
	s.session++
	s.navigationBusy.Set(false)
	s.page.Set("list")
	s.search.Set("")
	s.category.Set("")
	s.editing = nil
	s.message.Set("")
	s.notice.Set("")
	s.noticeExpires.Set(time.Time{})
	s.accounts.Set(nil)
	s.locked.Set(true)
	if s.store != nil {
		s.store.Close()
		s.store = nil
	}
	s.cx.DismissKeyboard()
}

func (s *state) addPage() {
	if s.locked.GetUntracked() || s.page.GetUntracked() != "list" || s.navigationBusy.GetUntracked() {
		return
	}
	s.cx.DismissKeyboard()
	s.editing = nil
	s.message.Set("")
	s.page.Set("add")
}

func (s *state) closeForm() {
	s.cx.DismissKeyboard()
	s.message.Set("")
	s.editing = nil
	s.page.Set("list")
}

func (s *state) editPage(a otp.Account) {
	if s.locked.GetUntracked() || s.page.GetUntracked() != "list" || s.navigationBusy.GetUntracked() {
		return
	}
	s.cx.DismissKeyboard()
	s.editing = &a
	s.message.Set("")
	s.page.Set("add")
}

func (s *state) saveAccount(a otp.Account) {
	if s.locked.GetUntracked() || s.store == nil || s.page.GetUntracked() != "add" || s.navigationBusy.GetUntracked() {
		return
	}
	if err := a.Normalize(); err != nil {
		s.message.Set(err.Error())
		return
	}
	all := slices.Clone(s.accounts.GetUntracked())
	for _, b := range all {
		if b.ID != a.ID && b.SameToken(a) {
			s.message.Set("此密钥已添加")
			return
		}
	}
	i := slices.IndexFunc(all, func(b otp.Account) bool { return b.ID == a.ID })
	if i < 0 {
		s.message.Set("账号已不存在")
		return
	}
	all[i] = a
	if err := s.store.Save(all); err != nil {
		s.message.Set("保存失败：" + err.Error())
		return
	}
	s.accounts.Set(all)
	s.category.Set("")
	s.search.Set("")
	s.message.Set("")
	s.page.Set("list")
	s.editing = nil
	s.flash("已保存")
	s.cx.DismissKeyboard()
}

func (s *state) importAccounts(incoming []otp.Account) {
	if s.locked.GetUntracked() || s.store == nil || s.page.GetUntracked() != "add" || s.navigationBusy.GetUntracked() {
		return
	}
	all := slices.Clone(s.accounts.GetUntracked())
	added := 0
	for _, a := range incoming {
		if err := a.Normalize(); err != nil {
			s.message.Set(err.Error())
			return
		}
		if slices.ContainsFunc(all, func(b otp.Account) bool { return a.SameToken(b) }) {
			continue
		}
		all = append(all, a)
		added++
	}
	if added == 0 {
		s.message.Set("此密钥已添加")
		return
	}
	if err := s.store.Save(all); err != nil {
		s.message.Set("保存失败：" + err.Error())
		return
	}
	s.accounts.Set(all)
	s.search.Set("")
	s.category.Set("")
	s.message.Set("")
	s.page.Set("list")
	s.flash(fmt.Sprintf("已添加 %d 个账号", added))
	s.cx.DismissKeyboard()
}

func (s *state) copy(id string) {
	if s.locked.GetUntracked() {
		return
	}
	for _, a := range s.accounts.GetUntracked() {
		if a.ID != id {
			continue
		}
		code, err := a.Code(s.cx.Now()) // Compute at click time, including across a time boundary.
		if err != nil {
			s.flash(err.Error())
			return
		}
		s.cx.SetClipboard(code)
		s.clipboardSeq++
		sequence := s.clipboardSeq
		s.flash("已复制")
		// Do not erase another app's clipboard or a newer code copied afterwards.
		s.cx.AfterFunc(30*time.Second, func() {
			if s.clipboardSeq != sequence {
				return
			}
			s.cx.ReadClipboard(func(text string) {
				if s.clipboardSeq == sequence && text == code {
					s.cx.SetClipboard("")
				}
			})
		})
		return
	}
}

func (s *state) flash(text string) {
	s.notice.Set(text)
	s.noticeExpires.Set(s.cx.Now().Add(3 * time.Second))
}

func (s *state) remove(a otp.Account) {
	s.cx.ShowAlert(core.AlertConfig{Title: "移除账号？", Message: a.Label() + " · " + a.Name, Cancelable: true,
		Actions: []core.AlertAction{{Label: "取消", Role: core.AlertCancel}, {Label: "移除", Role: core.AlertDestructive}}}, func(index int) {
		if index != 1 || s.store == nil {
			return
		}
		all := slices.DeleteFunc(slices.Clone(s.accounts.GetUntracked()), func(b otp.Account) bool { return a.ID == b.ID })
		if err := s.store.Save(all); err != nil {
			s.flash("移除失败：" + err.Error())
			return
		}
		selected := s.category.GetUntracked()
		if selected != "" && !slices.ContainsFunc(all, func(a otp.Account) bool { return categoryOf(a).ID == selected }) {
			s.category.Set("")
		}
		s.accounts.Set(all)
		s.flash("账号已移除")
	})
}

func (s *state) updateTray() {
	if s.tray == nil {
		return
	}
	locked, now := s.locked.Get(), s.now.Get()
	var entries []tray.Entry
	if !locked {
		for _, a := range sortAccounts(s.accounts.Get()) {
			code, err := a.Code(now)
			if err != nil {
				continue
			}
			title := a.Name
			entries = append(entries, tray.Entry{ID: a.ID, Group: categoryOf(a).Name, Title: title, Code: otp.Group(code), Remaining: a.Remaining(now)})
		}
	}
	s.tray.Update(entries, locked)
}

func decodeQR(data []byte) (string, error) {
	if len(data) > 16<<20 {
		return "", errors.New("图片过大，请选择小于 16 MB 的二维码图片")
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width > 4096 || cfg.Height > 4096 {
		return "", errors.New("无法读取图片，请使用 PNG 或 JPEG 二维码图片")
	}
	im, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return "", errors.New("无法读取二维码图片")
	}
	bm, err := gozxing.NewBinaryBitmapFromImage(im)
	if err != nil {
		return "", errors.New("无法识别二维码")
	}
	result, err := qrcode.NewQRCodeReader().Decode(bm, map[gozxing.DecodeHintType]interface{}{gozxing.DecodeHintType_TRY_HARDER: true})
	if err != nil {
		return "", errors.New("没有找到二维码，请选择完整清晰的二维码图片")
	}
	if _, err := otp.ParseURI(result.GetText()); err != nil {
		return "", err
	}
	return result.GetText(), nil
}
