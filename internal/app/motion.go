package app

import (
	"time"

	"github.com/oneo-me/nsgo/core"
)

const (
	pageEnterDuration = 240 * time.Millisecond
	pageExitDuration  = 200 * time.Millisecond
	pressDuration     = 110 * time.Millisecond
)

// pages keeps the list mounted so that returning from a task preserves its
// scroll position. Only the form stays alive for the duration of its exit.
func (s *state) pages(cx *core.Scope) core.Node {
	shown := core.NewSignal(cx, false)
	progress := core.NewAnimatedValue(cx, 0)
	var generation uint64
	cx.Cleanup(func() { s.navigationBusy.Set(false) })
	cx.Effect(func() {
		open := s.page.Get() == "add"
		reduced := cx.Env().ReduceMotion()
		cx.Untrack(func() {
			generation++
			current := generation
			if !open && !shown.GetUntracked() {
				progress.Set(0)
				s.navigationBusy.Set(false)
				return
			}
			if open && shown.GetUntracked() && !s.navigationBusy.GetUntracked() {
				progress.Set(1)
				return
			}
			target, duration := 0.0, pageExitDuration
			if open {
				target, duration = 1, pageEnterDuration
				shown.Set(true)
			}
			finish := func() {
				if current != generation {
					return
				}
				progress.Set(target)
				s.navigationBusy.Set(false)
				if !open {
					shown.Set(false)
				}
			}
			if reduced {
				progress.Set(target)
				finish()
				return
			}
			s.navigationBusy.Set(true)
			cx.StartAnimation(core.Timing(progress, target, core.TimingConfig{
				Duration: duration,
				Easing:   core.BezierEasing(core.Curve{X1: .2, Y1: 0, X2: 0, Y2: 1}),
			}), func(finished bool) {
				if finished {
					finish()
				}
			})
			// Fallback for platforms which omit an animation completion event.
			// The effect owns both callbacks, so reversing cancels the old exit.
			cx.AfterFunc(duration+32*time.Millisecond, finish)
		})
	})
	mapProgress := func(from, to float64) core.AnimatedNode {
		return core.Interpolate(progress, core.Interpolation{Input: []float64{0, 1}, Output: []float64{from, to}})
	}
	return core.View{TestID: "page-stack", Style: fillViewport.Merge(core.Style{Overflow: core.Hidden}), Children: []core.Node{
		core.View{TestID: "list-page", Style: fillViewport.Merge(core.Style{Animated: &core.AnimatedStyle{
			TranslateX: mapProgress(0, -12),
			Opacity:    core.Interpolate(progress, core.Interpolation{Input: []float64{0, .4, 1}, Output: []float64{1, 0, 0}}),
		}}), StyleFunc: func() core.Style {
			if shown.Get() && !s.navigationBusy.Get() {
				return core.Style{Visibility: core.VisibilityHidden}
			}
			return core.Style{Visibility: core.VisibilityVisible}
		}, AccessibilityElementsHidden: shown.Get, Children: []core.Node{s.listScreen(cx)}},
		core.Show{When: shown.Get, Then: func(cx *core.Scope) core.Node {
			return core.View{TestID: "form-page", Style: core.Style{
				Position: core.Absolute, Top: core.Pt(0), Right: core.Pt(0), Bottom: core.Pt(0), Left: core.Pt(0),
				Background: bg, ZIndex: 1, Animated: &core.AnimatedStyle{TranslateX: mapProgress(32, 0),
					Opacity: core.Interpolate(progress, core.Interpolation{Input: []float64{0, .2, 1}, Output: []float64{0, 0, 1}})},
			}, StyleFunc: adaptiveStyle(cx, core.Style{Background: bg}, nil),
				AccessibilityElementsHidden: func() bool { return s.page.Get() != "add" || s.navigationBusy.Get() },
				Children:                    []core.Node{s.importScreen(cx)}}
		}},
		// A transparent surface absorbs repeated taps while both pages move.
		core.Show{When: s.navigationBusy.Get, Then: func(*core.Scope) core.Node {
			return core.View{TestID: "navigation-blocker", NoFocus: true, AccessibilityElementsHidden: func() bool { return true },
				Style:   core.Style{Position: core.Absolute, Top: core.Pt(0), Right: core.Pt(0), Bottom: core.Pt(0), Left: core.Pt(0), ZIndex: 2},
				OnPress: func(core.PressEvent) {}}
		}},
		s.toast(),
	}}
}

// controlStyle gives buttons and menu actions the same small press response.
// Colors continue to use the live theme; reduced motion removes the scale.
func controlStyle(cx *core.Scope, base core.Style, dynamic func() core.Style) func() core.Style {
	themed := adaptiveStyle(cx, base, dynamic)
	return func() core.Style {
		style := themed()
		duration, scale := pressDuration, float32(.975)
		if cx.Env().ReduceMotion() {
			duration, scale = time.Nanosecond, 1
		}
		style.Transition = core.Transition{Duration: duration, Easing: core.EaseOut,
			Properties: core.TransitionOpacity | core.TransitionTransform | core.TransitionBackground | core.TransitionBorder}
		active := core.Style{Opacity: core.Alpha(.84)}
		if style.Active != nil {
			active = *style.Active
		}
		active.Transform = core.Transform{Scale: scale}
		style.Active = &active
		return style
	}
}
