package settings

import (
	"bytes"
	"testing"
	"time"

	"github.com/caelyreth/incipit/internal/app/keymap"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/ekesti/etch/ui"
)

func TestKeyrefChipSwapAnimates(t *testing.T) {
	t.Parallel()
	s, _ := keymapState()
	semantic := theme.DefaultSettings().Semantic()
	geom := chipGeometryFor(13)

	tester := newTester(t, func(c *ui.Ctx) {
		ui.Row(c).PadAll(16).Body(func() {
			s.keyChip(c, semantic, "test-host", keymap.NewPage, 13, geom)
		})
	}, 320, 120)

	tester.Frame()
	tester.Advance(time.Second)
	beforeImg := append([]byte(nil), tester.tv.Screenshot().Pix...)

	// Rebind to a wider multi-modifier chord so both keycaps and chip width
	// animate across intermediate frames instead of snapping in 1 frame.
	s.Data.Shortcuts[0].Bindings = []keymap.Chord{keymap.NewChord("k", keymap.ModifiersPrimary|keymap.ModifiersShift|keymap.ModifiersAlt)}
	tester.Frame()
	midImgs := make([][]byte, 0, 12)
	for range 12 {
		tester.tv.StepFrame(16 * time.Millisecond)
		midImgs = append(midImgs, append([]byte(nil), tester.tv.Screenshot().Pix...))
	}
	tester.Advance(time.Second)
	afterImg := append([]byte(nil), tester.tv.Screenshot().Pix...)

	if bytes.Equal(beforeImg, afterImg) {
		t.Fatal("expected keyChip pixels to change after rebinding")
	}
	sawIntermediate := false
	for _, pix := range midImgs {
		if !bytes.Equal(pix, beforeImg) && !bytes.Equal(pix, afterImg) {
			sawIntermediate = true
			break
		}
	}
	if !sawIntermediate {
		t.Fatal("expected keyChip swap to animate through intermediate frames instead of snapping immediately")
	}
}
