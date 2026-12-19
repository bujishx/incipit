package components

import "ekesti.dev/etch/ui"

// MenuIcon identifies an SVG icon shown beside a menu item, either template
// (tinted by item text color) or explicitly tinted.
type MenuIcon struct {
	Name   IconName
	Ink    ui.Color
	HasInk bool
}

// MenuIcon returns a template menu icon for n.
func (n IconName) MenuIcon() *MenuIcon {
	if n == "" {
		return nil
	}
	return &MenuIcon{Name: n}
}

// TintedMenuIcon returns a menu icon drawn in ink.
func (n IconName) TintedMenuIcon(ink ui.Color) *MenuIcon {
	if n == "" {
		return nil
	}
	return &MenuIcon{Name: n, Ink: ink, HasInk: true}
}

// AssignMenuIcon attaches icon n to item when n is non-empty.
func AssignMenuIcon(it *MenuEntry, n IconName) *MenuEntry {
	if it != nil && n != "" {
		it.icon = n.MenuIcon()
	}
	return it
}
