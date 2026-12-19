package components

import (
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
	"ekesti.dev/etch/gfx/svg"
	"ekesti.dev/etch/sys/input"
	"ekesti.dev/etch/ui"
)

// SettingRow is one labeled control inside a SettingGroup. Rows other than
// the last draw a hairline inset to the label column.
type SettingRow struct {
	Label           string
	Description     string
	Last            bool
	Indent          float32
	Control         func()
	Reset           func()
	ResetIcon       *svg.Doc
	LabelText       func()
	DescriptionText func()
	Footer          func()
}

func (r SettingRow) View(c *ui.Ctx, semantic theme.Theme) ui.Handle {
	scale := UIFontSize(c)
	inset := theme.Space16.DIPs(scale)
	lead := inset + r.Indent
	minTextW := 180 * scale / theme.DefaultUIFontSize
	return ui.Col(c).Shrink(0).W(ui.Pct(1)).MinW(ui.Px(0)).Body(func() {
		ui.Wrap(c).W(ui.Pct(1)).MinW(ui.Px(0)).
			MinH(ui.Px(theme.DefaultControls.Scaled(scale).Row+theme.Space12.DIPs(scale))).
			Align(ui.AlignSpaceBetween, ui.AlignCenter).
			Gap(theme.Space16.DIPs(scale)).
			Pad(ui.PadTRBL(theme.Space12.DIPs(scale), inset, theme.Space12.DIPs(scale), lead)).
			Body(func() {
				ui.Col(c).W(ui.Flex(1)).MinW(ui.Px(minTextW)).MaxW(ui.Pct(1)).Gap(theme.Space02.DIPs(scale)).Body(func() {
					ui.Row(c).W(ui.Pct(1)).MinW(ui.Px(0)).Align(ui.AlignStart, ui.AlignCenter).Gap(theme.Space04.DIPs(scale)).Body(func() {
						if r.LabelText != nil {
							r.LabelText()
						} else {
							Label(c, r.Label, theme.TextDefault, semantic.Text.Default).MinW(ui.Px(0))
						}
						if r.Reset != nil {
							IconButton{
								Key: "reset", Label: locales.ResetToDefault(), Icon: r.ResetIcon,
								Style: SubtleButton, Size: CompactButton, Action: r.Reset,
							}.View(c, semantic).Shrink(0)
						}
					})
					switch {
					case r.DescriptionText != nil:
						r.DescriptionText()
					case r.Description != "":
						Label(c, r.Description, theme.TextSmall, semantic.Text.Muted).W(ui.Pct(1)).MinW(ui.Px(0))
					}
				})
				if r.Control != nil {
					ui.Box(c).MinW(ui.Px(0)).MaxW(ui.Pct(1)).Body(r.Control)
				}
			})
		if r.Footer != nil {
			r.Footer()
		}
		if !r.Last {
			ui.Row(c).W(ui.Pct(1)).PadStart(lead).Body(func() {
				HorizontalDivider(c, semantic, VariantDivider)
			})
		}
	})
}

// SettingGroup is the card that holds one section's rows.
type SettingGroup struct {
	Key      string
	Label    string
	Children func()
}

func (g SettingGroup) View(c *ui.Ctx, semantic theme.Theme) ui.Handle {
	scale := UIFontSize(c)
	var out ui.Handle
	ui.Key(c, g.Key, func() {
		out = ui.Col(c).
			Access(ui.Access{Role: input.RoleGroup, Label: g.Label}).
			Shrink(0).W(ui.Pct(1)).MinW(ui.Px(0)).
			Radius(theme.DefaultControls.Scaled(scale).PanelRadius).
			Border(ui.Border{Width: 1, Color: semantic.Border.Variant}).
			Bg(semantic.Surface.Page).Clip(ui.ClipRounded).
			Body(g.Children)
	})
	return out
}

// SectionHeader titles a SettingGroup.
type SectionHeader struct {
	Label       string
	Description string
}

func (s SectionHeader) View(c *ui.Ctx, semantic theme.Theme) ui.Handle {
	scale := UIFontSize(c)
	return ui.Col(c).Shrink(0).W(ui.Pct(1)).MinW(ui.Px(0)).
		PadXY(theme.Space04.DIPs(scale), 0).Gap(theme.Space02.DIPs(scale)).
		Access(ui.Access{Role: input.RoleHeading, Label: s.Label}).Body(func() {
		pt := theme.TextDefault.Size(scale)
		ui.Text(c, s.Label, ui.TextStyle{
			Family:     theme.UIFontFamily,
			Size:       pt,
			LineHeight: theme.TextDefault.LineHeight(scale) / max(pt, 1),
			Weight:     600,
		}).Fg(semantic.Text.Heading).W(ui.Pct(1)).MinW(ui.Px(0))
		if s.Description != "" {
			Label(c, s.Description, theme.TextSmall, semantic.Text.Muted).W(ui.Pct(1)).MinW(ui.Px(0))
		}
	})
}
