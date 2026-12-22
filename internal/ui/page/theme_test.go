package page

import (
	"testing"

	"github.com/caelyreth/incipit/internal/editor/present"
	"github.com/caelyreth/incipit/internal/editor/profile"
	"github.com/caelyreth/incipit/internal/ui/theme"
)

func TestThemeWithPlainEmphasisDropsHighlightBackgroundAndUsesItalic(t *testing.T) {
	t.Parallel()
	semantic := theme.DefaultSettings().Semantic()

	highlighted := ThemeWith(semantic, ThemeOpts{})
	if highlighted[profile.GroupStrong].Set&present.SetBackground == 0 {
		t.Fatal("default Strong style missing highlight background")
	}
	if highlighted[profile.GroupEmphasis].Set&present.SetBackground == 0 {
		t.Fatal("default Emphasis style missing highlight background")
	}

	plain := ThemeWith(semantic, ThemeOpts{PlainEmphasis: true})
	strong := plain[profile.GroupStrong]
	if strong.Set&present.SetBackground != 0 || strong.Weight != 700 {
		t.Fatalf("plain Strong = %+v, want weight 700 with no background", strong)
	}
	em := plain[profile.GroupEmphasis]
	if em.Set&present.SetBackground != 0 || em.Set&present.SetItalic == 0 || !em.Italic {
		t.Fatalf("plain Emphasis = %+v, want italic with no background", em)
	}
}
