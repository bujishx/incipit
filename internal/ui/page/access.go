package page

import (
	"github.com/caelyreth/incipit/internal/editor/present"
	"github.com/caelyreth/incipit/locales"
	"ekesti.dev/etch/sys/input"
	"ekesti.dev/etch/ui"
)

func (el *Element) fieldValue() string {
	if el.Editor == nil || el.Editor.layout == nil {
		return ""
	}
	pc, ok := el.Editor.layout.lookup(el.Editor.Selection().Head)
	if !ok || pc.surface == nil {
		return ""
	}
	return pc.surface.text
}

// accessUnits projects each presentation unit as a positioned node in the
// page's accessibility tree. The boxes draw nothing and take no input;
// their roles, names, values and bounds let assistive technology move
// through the document by its units while the page's text client remains
// its one editing surface.
func (el *Element) accessUnits(c *ui.Ctx) {
	pl := el.Editor.layout
	// Described only for assistive technology: without it, a frame of a
	// long page builds no node for each of its units.
	if pl == nil || !c.Env().AccessibilityOn {
		return
	}
	top := el.Top - el.offset()
	for _, u := range pl.units {
		p := u.pres
		if u.accessKey == "" {
			u.accessKey = "page-unit-" + p.Unit.String()
		}
		role, description := accessRole(p)
		width := max(el.Editor.metrics.Width-u.x, 1)
		height := max(u.h, 1)
		ui.Key(c, u.accessKey, func() {
			ui.Box(c).
				Absolute().
				Pos(el.column+u.x, top+u.y).
				Size(ui.Px(width), ui.Px(height)).
				PassThrough().
				Access(ui.Access{
					Role:        role,
					Label:       accessName(p),
					Value:       p.Value(),
					Description: description,
					Level:       p.Level,
				})
		})
	}
}

// accessName is what assistive technology calls a unit: its words, or,
// with none, its role's name.
func accessName(p *present.Presentation) string {
	if label := p.Label(); label != "" {
		return label
	}
	switch p.Role {
	case "heading":
		return locales.RoleHeading()
	case "listitem":
		return locales.RoleListItem()
	case "code":
		return locales.RoleCode()
	case "math":
		return locales.RoleMath()
	case "separator":
		return locales.RoleSeparator()
	case "figure":
		return locales.RoleFigure()
	case "table":
		return locales.RoleTable()
	case "cell":
		return locales.RoleCell()
	case "columnheader":
		return locales.RoleColumnHeader()
	}
	return locales.RoleParagraph()
}

// accessRole is a presentation role's platform role and the app's name
// for it where the platform's is broader.
func accessRole(p *present.Presentation) (input.AccessRole, string) {
	switch p.Role {
	case "heading":
		return input.RoleHeading, ""
	case "listitem":
		return input.RoleListItem, ""
	case "code":
		return input.RoleText, locales.DescribeCode()
	case "math":
		return input.RoleText, locales.DescribeMath()
	case "separator":
		return input.RoleSeparator, ""
	case "figure":
		return input.RoleImage, ""
	case "table":
		return input.RoleTable, ""
	case "cell":
		return input.RoleCell, ""
	default:
		return input.RoleText, ""
	}
}

// toPage is an element point in page coordinates.
