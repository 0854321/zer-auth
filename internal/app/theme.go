package app

import "github.com/oneo-me/nsgo/core"

// adaptiveStyle updates color roles in place, so switching appearance never
// rebuilds the form or loses its inputs, menus or scroll position.
func adaptiveStyle(cx *core.Scope, base core.Style, dynamic func() core.Style) func() core.Style {
	return func() core.Style {
		var extra core.Style
		if dynamic != nil {
			extra = dynamic()
		}
		combined := base.Merge(extra)
		dark := cx.Dark()
		colors := core.Style{
			Background:       appearanceColor(combined.Background, dark),
			Color:            appearanceColor(combined.Color, dark),
			BorderColor:      appearanceColor(combined.BorderColor, dark),
			PlaceholderColor: appearanceColor(combined.PlaceholderColor, dark),
		}
		// Interaction styles keep their layout and opacity while adapting colors.
		adapt := func(s *core.Style) *core.Style {
			if s == nil {
				return nil
			}
			copy := *s
			copy.Background = appearanceColor(copy.Background, dark)
			copy.Color = appearanceColor(copy.Color, dark)
			copy.BorderColor = appearanceColor(copy.BorderColor, dark)
			copy.PlaceholderColor = appearanceColor(copy.PlaceholderColor, dark)
			return &copy
		}
		colors.Hover, colors.Active, colors.Focus = adapt(combined.Hover), adapt(combined.Active), adapt(combined.Focus)
		return extra.Merge(colors)
	}
}

func appearanceColor(c core.Color, dark bool) core.Color {
	if !dark {
		return c
	}
	switch c {
	case bg:
		return core.RGB(0x09090b)
	case ink:
		return core.RGB(0xfafafa)
	case muted:
		return core.RGB(0xa1a1aa)
	case line:
		return core.RGB(0x3f3f46)
	case subtle:
		return core.RGB(0x27272a)
	case danger:
		return core.RGB(0xf87171)
	}
	return c
}

// Android's native password transformation is reset when NSGo reapplies an
// unchanged input type during a style update. Remount only the masked field
// on appearance changes; its value stays in the form's existing signal.
type themedInput struct{ core.Input }

func (in themedInput) Render(cx *core.Scope) core.Node {
	if !in.Masked {
		return in.Input
	}
	return core.Dynamic(func(cx *core.Scope) core.Node {
		field := in.Input
		colors := adaptiveStyle(cx, field.Style, field.StyleFunc)()
		field.Style = field.Style.Merge(colors)
		field.StyleFunc = nil
		return field
	})
}
