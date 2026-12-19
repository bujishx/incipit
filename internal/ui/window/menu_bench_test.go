package window

import (
	"testing"
	"time"
)

// BenchmarkMenuSync is the menu's share of a frame the window draws anew:
// syncMenu, run by every View, against the frame itself, on the desk with
// a page in front.
func BenchmarkMenuSync(b *testing.B) {
	app, err := NewAppState()
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { app.Close() })
	app.MainMenu()
	tester := newWindowTester(b, app.View, 1200, 800)
	tester.Frame()
	app.selectMounted()
	app.Shell.ShowDesk()
	tester.Advance(time.Second) // the desk comes to rest
	if !app.Shell.OnDesk() || app.pageElement() == nil {
		b.Fatal("no page in front on the desk")
	}
	b.Run("sync", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			app.syncMenu()
		}
	})
	b.Run("frame", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			tester.Frame()
		}
	})
}
