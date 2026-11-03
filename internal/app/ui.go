package app

import (
	"github.com/oneo-me/nsgo/base"
	"github.com/oneo-me/nsgo/core"
	"github.com/oneo-me/nsgo/icons/lucide"
)

var (
	bg     = core.RGB(0xffffff)
	ink    = core.RGB(0x18181b)
	muted  = core.RGB(0x71717a)
	line   = core.RGB(0xe4e4e7)
	subtle = core.RGB(0xf4f4f5)
	danger = core.RGB(0xdc2626)
	// A zero flex basis keeps long pages inside their window's viewport.
	fillViewport  = core.Style{FlexGrow: 1, FlexShrink: 1, FlexBasis: core.Pt(0), MinHeight: core.Pt(0)}
	menuItemStyle = core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 9, Height: core.Pt(40), Padding: core.Symmetric(0, 10), CornerRadius: 4, Cursor: core.CursorPointer, Hover: &core.Style{Background: subtle}, Active: &core.Style{Background: line}}
	popupStyle    = core.Style{MinWidth: core.Pt(180), Padding: core.All(4), Gap: 2, Background: bg, BorderWidth: 1, BorderColor: line, CornerRadius: 7}
	backdropStyle = core.Style{Background: core.RGBA(0x000000, .25)}
)

func text(cx *core.Scope, value string, size core.Points, weight core.FontWeight, color core.Color) core.Text {
	return core.Text{Content: value, Style: core.Style{FontSize: size, FontWeight: weight, Color: color}, StyleFunc: adaptiveStyle(cx, core.Style{Color: color}, nil)}
}

func icon(cx *core.Scope, svg *core.SVG, size core.Points, color core.Color) core.Node {
	return core.Icon{SVG: svg, Style: core.Style{Width: core.Pt(size), Height: core.Pt(size), Color: color}, StyleFunc: adaptiveStyle(cx, core.Style{Color: color}, nil)}
}

func row(nodes ...core.Node) core.View {
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8}, Children: nodes}
}

func spacer() core.Node { return core.View{Style: core.Style{FlexGrow: 1}} }

func button(cx *core.Scope, id, title string, svg *core.SVG, primary bool, action func()) core.View {
	fill, color, border := bg, ink, line
	if primary {
		fill, color, border = ink, bg, ink
	}
	var children []core.Node
	if svg != nil {
		children = append(children, icon(cx, svg, 16, color))
	}
	if title != "" {
		children = append(children, text(cx, title, 13, core.FontWeightMedium, color))
	}
	return core.View{TestID: id, Role: core.RoleButton, Label: title, OnPress: func(core.PressEvent) { action() }, HitSlop: core.All(4),
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Gap: 7, Height: core.Pt(36), MinWidth: core.Pt(36), Padding: core.Symmetric(0, 12), Background: fill, BorderWidth: 1, BorderColor: border, CornerRadius: 6, Cursor: core.CursorPointer, Hover: &core.Style{Opacity: core.Alpha(.8)}, Active: &core.Style{Opacity: core.Alpha(.6)}}, Children: children, StyleFunc: adaptiveStyle(cx, core.Style{
			Background: fill, BorderColor: border,
			Hover: &core.Style{Opacity: core.Alpha(.8)}, Active: &core.Style{Opacity: core.Alpha(.6)}}, nil),
	}
}

func ghost(cx *core.Scope, id, label string, svg *core.SVG, action func()) core.View {
	b := button(cx, id, "", svg, false, action)
	b.Label = label
	b.Style = core.Style{Width: core.Pt(32), Height: core.Pt(32), CornerRadius: 6, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Cursor: core.CursorPointer, Hover: &core.Style{Background: subtle}, Active: &core.Style{Background: line}}
	b.HitSlop = core.All(6)
	b.StyleFunc = adaptiveStyle(cx, b.Style, nil)
	return b
}

func input(cx *core.Scope, id, label, placeholder string, value *core.Signal[string], masked, multiline bool) themedInput {
	in := base.Input{TestID: id, Label: label, Value: value.Get, OnChange: value.Set, Placeholder: placeholder, Masked: masked, Multiline: multiline, MaxLength: 4096, NoAutoCorrect: true, AutoCapitalize: core.AutoCapitalizeNone,
		Style: core.Style{Height: core.Pt(40), Padding: core.Symmetric(0, 12), FontSize: 14, Color: ink, Background: bg, BorderWidth: 1, BorderColor: line, CornerRadius: 6, PlaceholderColor: muted, Focus: &core.Style{BorderColor: ink}}, StyleFunc: adaptiveStyle(cx, core.Style{Color: ink, Background: bg, BorderColor: line, PlaceholderColor: muted, Focus: &core.Style{BorderColor: ink}}, nil),
	}
	if multiline {
		in.Style.Height = core.Pt(112)
		in.Style.Padding = core.All(12)
		in.MaxLength = 128 << 10
	}
	return themedInput{Input: in}
}

func field(cx *core.Scope, id, label, placeholder string, value *core.Signal[string], masked, multiline bool, submit ...func()) core.Node {
	in := input(cx, id, label, placeholder, value, masked, multiline)
	if len(submit) > 0 {
		in.OnSubmit = func(string) { submit[0]() }
	}
	return core.View{Style: core.Style{Gap: 8}, Children: []core.Node{text(cx, label, 13, core.FontWeightMedium, ink), in}}
}

func brand(cx *core.Scope) core.Node {
	return row(core.View{Style: core.Style{Width: core.Pt(28), Height: core.Pt(28), Background: ink, CornerRadius: 7, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter}, Children: []core.Node{icon(cx, lucide.KeyRound(), 16, bg)}, StyleFunc: adaptiveStyle(cx, core.Style{Background: ink}, nil)}, text(cx, "ZerAuth", 18, core.FontWeightSemibold, ink))
}

func providerMark(cx *core.Scope, p provider, size core.Points) core.Node {
	var mark core.Node = icon(cx, lucide.KeyRound(), 14, muted)
	if p.Mark != "" {
		font := core.Points(14)
		if len(p.Mark) > 1 {
			font = 10
		}
		mark = text(cx, p.Mark, font, core.FontWeightBold, ink)
	}
	return core.View{Style: core.Style{Width: core.Pt(size), Height: core.Pt(size), CornerRadius: 5, Background: subtle, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter}, Children: []core.Node{mark}, StyleFunc: adaptiveStyle(cx, core.Style{Background: subtle}, nil)}
}

func (s *state) feedback() core.Node {
	cx := s.cx
	return core.Show{When: func() bool { return s.message.Get() != "" }, Then: func(*core.Scope) core.Node {
		return core.Text{TestID: "error", ContentFunc: s.message.Get, LiveRegion: core.LiveRegionPolite, Style: core.Style{FontSize: 12, LineHeight: 18, Color: danger}, StyleFunc: adaptiveStyle(cx, core.Style{Color: danger}, nil)}
	}}
}

func (s *state) toast() core.Node {
	cx := s.cx
	return core.Show{When: func() bool { return s.notice.Get() != "" }, Then: func(*core.Scope) core.Node {
		return core.Text{TestID: "notice", ContentFunc: s.notice.Get, LiveRegion: core.LiveRegionPolite, Style: core.Style{Position: core.Absolute, Bottom: core.Pt(16), Left: core.Pt(20), Right: core.Pt(20), ZIndex: 10, FontSize: 13, Color: bg, Background: ink, Padding: core.All(12), CornerRadius: 7}, StyleFunc: adaptiveStyle(cx, core.Style{
			Color: bg, Background: ink,
		}, nil),
		}
	}}
}

func pageContent(cx *core.Scope, nodes ...core.Node) core.Node {
	return core.Scroll{TestID: "page-content", Style: fillViewport, Children: []core.Node{core.View{Style: core.Style{Padding: core.All(24), Gap: 20, Width: core.Pct(100), MaxWidth: core.Pt(560), AutoMargin: core.SidesHorizontal, PaddingEnv: core.EnvEdges{Bottom: core.EnvKeyboard}}, Children: nodes}}}
}

func (s *state) lockScreen(cx *core.Scope) core.Node {
	create := !s.exists.GetUntracked()
	title := "解锁保险库"
	if create {
		title = "创建保险库"
	}
	confirm := core.Show{When: func() bool { return create }, Then: func(*core.Scope) core.Node {
		return field(cx, "confirm-password", "确认密码", "再次输入主密码", s.confirm, true, false, s.unlock)
	}}
	b := button(cx, "unlock", title, nil, true, s.unlock)
	b.Disabled = s.busy.Get
	b.Children = []core.Node{core.Text{ContentFunc: func() string {
		if s.busy.Get() {
			return "正在解锁…"
		}
		return title
	}, Style: core.Style{FontSize: 13, FontWeight: core.FontWeightMedium, Color: bg}, StyleFunc: adaptiveStyle(cx, core.Style{Color: bg}, nil),
	}}
	b.StyleFunc = func() core.Style {
		if s.busy.Get() {
			return core.Style{Opacity: core.Alpha(.5)}
		}
		return core.Style{}
	}
	b.StyleFunc = adaptiveStyle(cx, b.Style, b.StyleFunc)
	cx.OnKey("enter", s.unlock)
	var content core.Node
	if s.fatal != "" {
		content = text(cx, s.fatal, 13, core.FontWeightNormal, danger)
	} else {
		content = core.View{Style: core.Style{Gap: 20, Padding: core.All(24), BorderWidth: 1, BorderColor: line, CornerRadius: 10}, Children: []core.Node{
			text(cx, title, 18, core.FontWeightSemibold, ink), field(cx, "password", "主密码", "至少 8 个字符", s.password, true, false, s.unlock), confirm, s.feedback(), b,
			core.Show{When: func() bool { return create }, Then: func(*core.Scope) core.Node {
				return text(cx, "主密码无法找回，请妥善保存。", 12, core.FontWeightNormal, muted)
			}},
		}, StyleFunc: adaptiveStyle(cx, core.Style{BorderColor: line}, nil),
		}
	}
	return pageContent(cx, brand(cx), content)
}

func segmented(cx *core.Scope, mode *core.Signal[string]) core.Node {
	return core.View{Style: core.Style{Direction: core.Row, Gap: 4, Padding: core.All(4), Background: subtle, CornerRadius: 8}, Children: []core.Node{choice(cx, "tab-manual", "密钥", "manual", mode), choice(cx, "tab-link", "链接 / 二维码", "link", mode)}, StyleFunc: adaptiveStyle(cx, core.Style{Background: subtle}, nil)}
}

func choice(cx *core.Scope, id, title, value string, selected *core.Signal[string]) core.View {
	b := button(cx, id, title, nil, false, func() { selected.Set(value) })
	b.Style.FlexGrow, b.Style.FlexBasis, b.Style.Height = 1, core.Pt(0), core.Pt(32)
	b.StyleFunc = func() core.Style {
		if selected.Get() == value {
			return core.Style{Background: bg, BorderColor: line}
		}
		return core.Style{Background: subtle, BorderColor: subtle}
	}
	b.StyleFunc = adaptiveStyle(cx, b.Style, b.StyleFunc)
	return b
}
