package window

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/caelyreth/incipit/internal/app/export"
)

func TestShownPicturesInitializesWakeCallback(t *testing.T) {
	t.Parallel()
	app, err := NewAppState()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = app.Close() }()

	if pics := app.pictures(); pics == nil || pics.Wake == nil {
		t.Fatalf("shownPictures = %#v, want non-nil Wake callback", pics)
	}
	_, _ = app.thumbnail("missing-hash", time.Now())
	if app.cardPictures == nil || app.cardPictures.Wake == nil {
		t.Fatalf("cardPictures = %#v, want non-nil Wake callback", app.cardPictures)
	}
}

func TestExportPicturesWakeAndBackgroundFailAreRaceFree(t *testing.T) {
	t.Parallel()
	app, err := NewAppState()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = app.Close() }()

	pics := app.newExportPictures()
	if pics == nil || pics.Wake == nil {
		t.Fatalf("export pictures = %#v, want non-nil Wake callback", pics)
	}
	app.exporting = &exportJob{
		name:     "Notes",
		dir:      t.TempDir(),
		plan:     &export.Plan{},
		pictures: pics,
	}

	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			pics.Wake()
			app.onUI(func() { app.fail("Export dialog", errors.New("permission denied")) })
		}()
	}
	wg.Wait()

	changes := app.Notices.take()
	if len(changes) == 0 {
		t.Fatal("expected background onUI(fail) notices to be queued")
	}
}
