package app

import (
	"strconv"
	"strings"

	"github.com/oneo-me/nsgo/base"
	"github.com/oneo-me/nsgo/core"
	"github.com/oneo-me/nsgo/icons/lucide"

	"zer-auth/internal/otp"
)

func platformPicker(cx *core.Scope, selected *core.Signal[string], choose func(provider)) core.Node {
	var items []core.Node
	for _, p := range providers {
		items = append(items, base.MenuItem{TestID: "provider-" + p.ID, Label: p.Name, Style: menuItemStyle, OnSelect: func() { choose(p) }, Children: []core.Node{providerMark(cx, p, 24), text(cx, p.Name, 13, core.FontWeightNormal, ink), spacer(), core.Show{When: func() bool { return selected.Get() == p.ID }, Then: func(*core.Scope) core.Node { return icon(cx, lucide.Check(), 14, ink) }}}, StyleFunc: adaptiveStyle(cx, menuItemStyle, nil)})
	}
	return core.View{Style: core.Style{Gap: 8}, Children: []core.Node{text(cx, "平台", 13, core.FontWeightMedium, ink),
		base.Menu{TestID: "provider-picker", Label: "选择平台", Placement: core.PlaceBottom, Offset: 5, Margin: 12, Style: core.Style{Height: core.Pt(40), Padding: core.Symmetric(0, 12), BorderWidth: 1, BorderColor: line, CornerRadius: 6, Cursor: core.CursorPointer}, PopupStyle: popupStyle.Merge(core.Style{MinWidth: core.Pt(240)}), BackdropStyle: backdropStyle,
			Trigger: core.Dynamic(func(*core.Scope) core.Node {
				p := providerByID(selected.Get())
				r := row(providerMark(cx, p, 24), text(cx, p.Name, 14, core.FontWeightNormal, ink), spacer(), icon(cx, lucide.ChevronDown(), 14, muted))
				r.Style.FlexGrow = 1
				return r
			}), Children: items, StyleFunc: adaptiveStyle(cx, core.Style{
				BorderColor: line,
			}, nil), PopupStyleFunc: adaptiveStyle(cx, popupStyle.
				Merge(core.Style{MinWidth: core.Pt(240)}), nil),
		},
	},
	}
}

func (s *state) importScreen(cx *core.Scope) core.Node {
	mode, selected := core.NewSignal(cx, "manual"), core.NewSignal(cx, "google")
	uri, issuer, name, secret := core.NewSignal(cx, ""), core.NewSignal(cx, ""), core.NewSignal(cx, ""), core.NewSignal(cx, "")
	algorithm, digits, period := core.NewSignal(cx, "SHA1"), core.NewSignal(cx, "6"), core.NewSignal(cx, "30")
	advanced, qrBusy := core.NewSignal(cx, false), core.NewSignal(cx, false)
	editing := s.editing
	if editing != nil {
		selected.Set(providerForIssuer(editing.Issuer).ID)
		issuer.Set(editing.Issuer)
		name.Set(editing.Name)
		secret.Set(editing.Secret)
		algorithm.Set(editing.Algorithm)
		digits.Set(strconv.Itoa(editing.Digits))
		period.Set(strconv.Itoa(editing.Period))
	}
	back := func() { s.message.Set(""); s.page.Set("list"); s.editing = nil }
	choose := func(p provider) {
		if selected.GetUntracked() != p.ID {
			selected.Set(p.ID)
			if editing == nil {
				algorithm.Set(p.Algorithm)
				digits.Set(strconv.Itoa(p.Digits))
				period.Set(strconv.Itoa(p.Period))
			}
		}
		s.message.Set("")
	}
	submit := func() {
		if qrBusy.GetUntracked() {
			return
		}
		if mode.GetUntracked() == "link" {
			accounts, err := otp.ParseURIs(uri.GetUntracked())
			if err != nil {
				s.message.Set(err.Error())
				return
			}
			s.importAccounts(accounts)
			return
		}
		p, err := strconv.Atoi(period.GetUntracked())
		if err != nil || p < 1 {
			s.message.Set("请输入有效的刷新周期")
			return
		}
		d, _ := strconv.Atoi(digits.GetUntracked())
		service := providerByID(selected.GetUntracked()).Name
		if selected.GetUntracked() == "custom" {
			service = strings.TrimSpace(issuer.GetUntracked())
		}
		label := strings.TrimSpace(name.GetUntracked())
		if label == "" {
			label = nextAccountName(s.accounts.GetUntracked(), service)
		}
		a := otp.Account{Issuer: service, Name: label, Secret: secret.GetUntracked(), Algorithm: algorithm.GetUntracked(), Digits: d, Period: p}
		if editing != nil {
			a.ID = editing.ID
			s.saveAccount(a)
		} else {
			s.importAccounts([]otp.Account{a})
		}
	}
	pickQR := func() {
		if qrBusy.GetUntracked() {
			return
		}
		session := s.session
		cx.PickImages(core.PickOptions{MaxDimension: 2048, Format: core.PickCompatible}, func(files []core.PickedFile) {
			if len(files) == 0 || cx.Disposed() || session != s.session {
				return
			}
			qrBusy.Set(true)
			s.message.Set("")
			go func() {
				decoded, err := decodeQR(files[0].Data)
				cx.Post(func() {
					qrBusy.Set(false)
					if err != nil {
						s.message.Set(err.Error())
						return
					}
					uri.Set(decoded)
				})
			}()
		})
	}
	title, cta := "添加账号", "添加"
	if editing != nil {
		title, cta = "编辑账号", "保存"
	}
	secretInput := input(cx, "secret", "密钥", "输入设置密钥", secret, true, false)
	secretInput.OnSubmit = func(string) { submit() }
	advancedButton := core.View{TestID: "advanced-toggle", Label: "高级选项", Role: core.RoleButton, Expanded: advanced.Get, OnPress: func(core.PressEvent) { advanced.Set(!advanced.GetUntracked()) }, Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8, Height: core.Pt(36), Cursor: core.CursorPointer}, Children: []core.Node{icon(cx, lucide.SlidersHorizontal(), 14, muted), text(cx, "高级选项", 12, core.FontWeightMedium, muted), spacer(), core.Icon{SVGFunc: func() *core.SVG {
		if advanced.Get() {
			return lucide.ChevronUp()
		}
		return lucide.ChevronDown()
	}, Style: core.Style{Width: core.Pt(14), Height: core.Pt(14), Color: muted}, StyleFunc: adaptiveStyle(cx, core.Style{
		Color: muted}, nil),
	}},
	}
	var body []core.Node
	if editing == nil {
		body = append(body, segmented(cx, mode))
	}
	body = append(body, core.Show{When: func() bool { return mode.Get() == "manual" }, Then: func(*core.Scope) core.Node {
		return core.View{Style: core.Style{Gap: 20}, Children: []core.Node{
			platformPicker(cx, selected, choose),
			core.Show{When: func() bool { return selected.Get() == "custom" }, Then: func(*core.Scope) core.Node {
				return field(cx, "issuer", "平台名称", "自定义平台", issuer, false, false)
			}},
			core.View{Style: core.Style{Gap: 8}, Children: []core.Node{row(text(cx, "密钥", 13, core.FontWeightMedium, ink), spacer(), button(cx, "paste-secret", "粘贴", lucide.ClipboardPaste(), false, func() {
				cx.ReadClipboard(func(v string) {
					if !cx.Disposed() {
						v = strings.TrimSpace(v)
						if v == "" {
							s.message.Set("剪贴板中没有可粘贴的文本")
							return
						}
						secret.Set(v)
						s.message.Set("")
						s.flash("已粘贴密钥")
					}
				})
			})), secretInput},
			},
			field(cx, "account-name", "备注（可选）", "邮箱或账号名称", name, false, false), advancedButton,
			core.Show{When: advanced.Get, Then: func(*core.Scope) core.Node {
				return core.View{Style: core.Style{Gap: 18, Padding: core.All(16), Background: subtle, CornerRadius: 8}, Children: []core.Node{
					core.View{Style: core.Style{Gap: 8}, Children: []core.Node{text(cx, "算法", 12, core.FontWeightMedium, ink), row(choice(cx, "sha1", "SHA1", "SHA1", algorithm), choice(cx, "sha256", "SHA256", "SHA256", algorithm), choice(cx, "sha512", "SHA512", "SHA512", algorithm))}},
					core.View{Style: core.Style{Gap: 8}, Children: []core.Node{text(cx, "位数", 12, core.FontWeightMedium, ink), row(choice(cx, "digits6", "6 位", "6", digits), choice(cx, "digits8", "8 位", "8", digits))}},
					field(cx, "period", "刷新周期（秒）", "30", period, false, false),
				}, StyleFunc: adaptiveStyle(cx, core.Style{Background: subtle}, nil),
				}
			}},
		},
		}
	}, Else: func(*core.Scope) core.Node {
		return core.View{Style: core.Style{Gap: 16}, Children: []core.Node{
			field(cx, "import-uri", "验证器链接", "otpauth://totp/…", uri, false, true),
			row(button(cx, "paste-uri", "粘贴", lucide.ClipboardPaste(), false, func() {
				cx.ReadClipboard(func(v string) {
					if !cx.Disposed() {
						if strings.TrimSpace(v) == "" {
							s.message.Set("剪贴板中没有可粘贴的文本")
							return
						}
						uri.Set(v)
						s.message.Set("")
						s.flash("已粘贴链接")
					}
				})
			}), button(cx, "import-qr", "二维码图片", lucide.QrCode(), false, pickQR)),
			core.Show{When: qrBusy.Get, Then: func(*core.Scope) core.Node { return text(cx, "正在识别…", 12, core.FontWeightNormal, muted) }},
		},
		}
	}}, s.feedback())
	save := button(cx, "save-account", cta, nil, true, submit)
	save.Disabled = qrBusy.Get
	return core.View{Style: fillViewport, Children: []core.Node{
		core.View{Style: core.Style{Padding: core.Edges{Top: 16, Left: 16, Right: 20, Bottom: 4}}, Children: []core.Node{row(ghost(cx, "back", "返回", lucide.ChevronLeft(), back), text(cx, title, 16, core.FontWeightSemibold, ink))}},
		pageContent(cx, body...), s.toast(),
		core.View{Style: core.Style{Padding: core.Symmetric(16, 24), BorderColor: line, Borders: core.Edges{Top: 1}}, Children: []core.Node{save}, StyleFunc: adaptiveStyle(cx, core.Style{BorderColor: line}, nil)},
	},
	}
}
