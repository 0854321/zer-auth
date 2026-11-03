package app

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/oneo-me/nsgo/base"
	"github.com/oneo-me/nsgo/core"
	"github.com/oneo-me/nsgo/icons/lucide"

	"zer-auth/internal/otp"
)

func (s *state) filtered() []otp.Account {
	query, selected := strings.ToLower(strings.TrimSpace(s.search.Get())), s.category.Get()
	var out []otp.Account
	for _, a := range s.accounts.Get() {
		c := categoryOf(a)
		if selected != "" && selected != c.ID {
			continue
		}
		if query == "" || strings.Contains(strings.ToLower(a.Issuer+" "+a.Name+" "+c.Name), query) {
			out = append(out, a)
		}
	}
	return sortAccounts(out)
}

func (s *state) categoryPicker() core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		categories := categoriesOf(s.accounts.Get())
		selectCategory := func(id string) func() { return func() { s.category.Set(id) } }
		items := []core.Node{base.MenuItem{TestID: "filter-all", Label: "全部平台", Style: menuItemStyle, OnSelect: selectCategory(""), Children: []core.Node{text(cx, "全部平台", 13, core.FontWeightMedium, ink)}, StyleFunc: adaptiveStyle(cx, menuItemStyle, nil)}}
		for _, c := range categories {
			items = append(items, base.MenuItem{TestID: "filter-" + c.ID, Label: c.Name, Style: menuItemStyle, OnSelect: selectCategory(c.ID), Children: []core.Node{providerMark(cx, providerByID(c.ID), 22), text(cx, c.Name, 13, core.FontWeightNormal, ink), spacer(), text(cx, strconv.Itoa(c.Count), 11, core.FontWeightNormal, muted)}, StyleFunc: adaptiveStyle(cx, menuItemStyle, nil)})
		}
		return base.Menu{TestID: "category-filter", Label: "筛选平台", Placement: core.PlaceBottom, Offset: 5, Margin: 12,
			Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Padding: core.Symmetric(0, 10), Height: core.Pt(32), Gap: 6, BorderWidth: 1, BorderColor: line, CornerRadius: 6, Cursor: core.CursorPointer}, PopupStyle: popupStyle, BackdropStyle: backdropStyle,
			Trigger: row(core.Text{ContentFunc: func() string {
				for _, c := range categories {
					if c.ID == s.category.Get() {
						return c.Name
					}
				}
				return "全部平台"
			}, Style: core.Style{FontSize: 12, Color: ink}, StyleFunc: adaptiveStyle(cx, core.Style{
				Color: ink,
			}, nil),
			}, icon(cx, lucide.ChevronDown(), 13, muted)),
			Children: []core.Node{core.Scroll{TestID: "category-options", Style: core.Style{MaxHeight: core.Pt(320), FlexShrink: 1}, Children: items}}, StyleFunc: adaptiveStyle(cx, core.Style{
				BorderColor: line}, nil), PopupStyleFunc: adaptiveStyle(cx, popupStyle, nil),
		}
	})
}

func (s *state) listScreen(cx *core.Scope) core.Node {
	search := row(icon(cx, lucide.Search(), 15, muted), base.Input{TestID: "search", Label: "搜索账号", Placeholder: "搜索账号", Value: s.search.Get, OnChange: func(q string) { s.search.Set(q) }, NoAutoCorrect: true, Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), FontSize: 13, Color: ink, PlaceholderColor: muted, Height: core.Pt(36)}, StyleFunc: adaptiveStyle(cx, core.Style{
		Color: ink, PlaceholderColor: muted}, nil),
	})
	search.Style = search.Style.Merge(core.Style{BorderWidth: 1, BorderColor: line, Padding: core.Symmetric(0, 10), CornerRadius: 6})
	search.StyleFunc = adaptiveStyle(cx, search.Style, nil)
	groups := core.Each(func() []category { return categoriesOf(s.filtered()) }, func(c category) string { return c.ID }, func(cx *core.Scope, group func() category, _ func() int) core.Node {
		c := group()
		return core.View{TestID: "group-" + c.ID, Style: core.Style{Gap: 10}, Children: []core.Node{
			row(providerMark(cx, providerByID(c.ID), 24), text(cx, c.Name, 13, core.FontWeightSemibold, ink), core.Text{ContentFunc: func() string { return strconv.Itoa(group().Count) }, Style: core.Style{FontSize: 11, Color: muted}, StyleFunc: adaptiveStyle(cx, core.Style{
				Color: muted,
			}, nil),
			}),
			core.View{Style: core.Style{BorderWidth: 1, BorderColor: line, CornerRadius: 8, Overflow: core.Hidden}, Children: []core.Node{
				core.Each(func() []otp.Account {
					var out []otp.Account
					for _, a := range s.filtered() {
						if categoryOf(a).ID == c.ID {
							out = append(out, a)
						}
					}
					return out
				}, func(a otp.Account) string { return a.ID }, func(cx *core.Scope, a func() otp.Account, index func() int) core.Node {
					return core.View{StyleFunc: adaptiveStyle(cx, core.Style{}, func() core.Style {
						if index() > 0 {
							return core.Style{Borders: core.Edges{Top: 1}, BorderColor: line}
						}
						return core.Style{}
					}),
						Children: []core.Node{core.Dynamic(func(cx *core.Scope) core.Node { return s.accountCard(cx, a()) })}}
				}),
			}, StyleFunc: adaptiveStyle(cx, core.Style{
				BorderColor: line}, nil),
			},
		},
		}
	})
	return core.View{Style: fillViewport.Merge(core.Style{Width: core.Pct(100), MaxWidth: core.Pt(720), AutoMargin: core.SidesHorizontal}), Children: []core.Node{
		core.View{Style: core.Style{Padding: core.Edges{Top: 20, Left: 20, Right: 20, Bottom: 16}, Gap: 16}, Children: []core.Node{
			row(brand(cx), spacer(), ghost(cx, "lock", "锁定", lucide.LockKeyhole(), s.lock), button(cx, "add-account", "添加", lucide.Plus(), true, s.addPage)), search,
			row(s.categoryPicker(), spacer(), core.Text{ContentFunc: func() string { return fmt.Sprintf("%d 个账号", len(s.filtered())) }, Style: core.Style{FontSize: 12, Color: muted}, StyleFunc: adaptiveStyle(cx, core.Style{
				Color: muted,
			}, nil),
			}),
		},
		},
		core.Scroll{TestID: "accounts", Style: fillViewport, Children: []core.Node{
			core.View{Style: core.Style{Gap: 24, Padding: core.Edges{Left: 20, Right: 20, Bottom: 24}}, Children: []core.Node{
				core.Show{When: func() bool { return len(s.filtered()) == 0 }, Then: func(*core.Scope) core.Node {
					return core.View{Style: core.Style{Padding: core.Symmetric(60, 0), AlignItems: core.AlignCenter, Gap: 14}, Children: []core.Node{icon(cx, lucide.KeyRound(), 24, muted), core.Text{ContentFunc: func() string {
						if s.search.Get() != "" || s.category.Get() != "" {
							return "没有匹配的账号"
						}
						return "暂无账号"
					}, Style: core.Style{FontSize: 13, Color: muted}, StyleFunc: adaptiveStyle(cx, core.Style{
						Color: muted,
					}, nil),
					}},
					}
				}}, groups,
			},
			},
		},
		}, s.toast(),
	},
	}
}

func (s *state) accountCard(cx *core.Scope, a otp.Account) core.Node {
	return core.View{TestID: "account-" + a.ID, Style: core.Style{Padding: core.All(14), Gap: 8}, Children: []core.Node{
		row(core.Text{Content: a.Name, MaxLines: 1, Style: core.Style{FlexGrow: 1, FlexShrink: 1, FontSize: 13, Color: muted}, StyleFunc: adaptiveStyle(cx, core.Style{
			Color: muted}, nil),
		},
			base.Menu{TestID: "account-menu-" + a.ID, Label: "账号操作", Placement: core.PlaceBottom, Align: core.AlignEnd, Offset: 5, Style: core.Style{Width: core.Pt(28), Height: core.Pt(24), AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, CornerRadius: 4, Cursor: core.CursorPointer, Hover: &core.Style{Background: subtle}}, PopupStyle: popupStyle, BackdropStyle: backdropStyle, Trigger: icon(cx, lucide.Ellipsis(), 16, muted), Children: []core.Node{
				base.MenuItem{TestID: "edit-" + a.ID, Label: "编辑", Style: menuItemStyle, OnSelect: func() { s.editPage(a) }, Children: []core.Node{icon(cx, lucide.Pencil(), 14, ink), text(cx, "编辑", 13, core.FontWeightNormal, ink)}, StyleFunc: adaptiveStyle(cx, menuItemStyle, nil)},
				base.MenuItem{TestID: "remove-" + a.ID, Label: "移除", Style: menuItemStyle, OnSelect: func() { s.remove(a) }, Children: []core.Node{icon(cx, lucide.Trash(), 14, danger), text(cx, "移除", 13, core.FontWeightNormal, danger)}, StyleFunc: adaptiveStyle(cx, menuItemStyle, nil)},
			}, StyleFunc: adaptiveStyle(cx, core.Style{
				Hover: &core.Style{Background: subtle}}, nil), PopupStyleFunc: adaptiveStyle(cx, popupStyle, nil),
			}),
		core.View{TestID: "copy-" + a.ID, Label: "复制 " + a.Name + " 验证码", Role: core.RoleButton, OnPress: func(core.PressEvent) { s.copy(a.ID) }, Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10, Height: core.Pt(36), Cursor: core.CursorPointer, Active: &core.Style{Opacity: core.Alpha(.6)}}, Children: []core.Node{
			core.Text{TestID: "code-" + a.ID, ContentFunc: func() string { code, _ := a.Code(s.now.Get()); return otp.Group(code) }, StyleFunc: adaptiveStyle(cx, core.Style{}, func() core.Style {
				color := ink
				if a.Remaining(s.
					now.Get()) <= 5 {
					color = danger
				}
				return core.Style{FontSize: 28, FontFamily: "monospace", FontWeight: core.FontWeightSemibold, LetterSpacing: 1.5, Color: color}
			}),
			}, spacer(),
			core.Text{ContentFunc: func() string { return fmt.Sprintf("%ds", a.Remaining(s.now.Get())) }, Style: core.Style{FontSize: 11, FontFamily: "monospace", Color: muted}, StyleFunc: adaptiveStyle(cx, core.Style{
				Color: muted}, nil,
			),
			}, icon(cx, lucide.Copy(), 15, muted),
		}, StyleFunc: adaptiveStyle(cx, core.Style{
			Active: &core.Style{Opacity: core.Alpha(.6)}}, nil),
		},
		core.View{Style: core.Style{Height: core.Pt(2), Background: subtle, CornerRadius: 1, Overflow: core.Hidden}, Children: []core.Node{core.View{StyleFunc: adaptiveStyle(cx, core.Style{}, func() core.Style {
			color := ink
			if a.Remaining(s.
				now.Get()) <= 5 {
				color = danger
			}
			return core.Style{Height: core.Pt(2), Width: core.Pct(float32(a.Remaining(s.now.Get())) / float32(a.Period) * 100), Background: color}
		}),
		}}, StyleFunc: adaptiveStyle(cx, core.Style{
			Background: subtle,
		}, nil),
		},
	},
	}
}
