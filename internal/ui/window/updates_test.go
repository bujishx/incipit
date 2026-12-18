package window

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/caelyreth/incipit/internal/app/keymap"
	appsettings "github.com/caelyreth/incipit/internal/app/settings"
	appupdater "github.com/caelyreth/incipit/internal/app/updater"
	"github.com/caelyreth/incipit/locales"
	"github.com/ekesti/etch/sys/menu"
	sysupdater "github.com/ekesti/etch/sys/updater"
)

type stubUpdaterBackend struct {
	mu       sync.Mutex
	avail    sysupdater.Availability
	channel  string
	locale   string
	rel      *appupdater.Release
	err      error
	relaunch bool
}

func (b *stubUpdaterBackend) Availability() sysupdater.Availability {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.avail
}
func (b *stubUpdaterBackend) Target() string         { return "darwin-arm64" }
func (b *stubUpdaterBackend) CurrentVersion() string { return "0.1.0" }
func (b *stubUpdaterBackend) Channel() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.channel
}
func (b *stubUpdaterBackend) DefaultChannel() string { return appupdater.ChannelRelease }
func (b *stubUpdaterBackend) SetChannel(ch string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.channel = ch
}
func (b *stubUpdaterBackend) Locale() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.locale
}
func (b *stubUpdaterBackend) CheckWith(ctx context.Context, opts sysupdater.CheckOptions) (*appupdater.Release, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.err != nil {
		return nil, b.err
	}
	return b.rel, nil
}
func (b *stubUpdaterBackend) Relaunch() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.relaunch = true
}

func TestMenuCheckForUpdatesOpensUpdatesSettingsAndChecks(t *testing.T) {
	app, err := OpenAppState(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()

	// macOS: Check for Updates sits right after About + Separator, before Settings.
	macMenu := app.mainMenuFor("darwin")
	appMenu := macMenu.Items()[0].Submenu
	if len(appMenu) < 5 || appMenu[0].Role != menu.RoleAbout || appMenu[2].Label != locales.CommandCheckUpdates()+"…" {
		t.Fatalf("unexpected macOS AppMenu layout: %#v", appMenu)
	}

	// Non-macOS: Check for Updates sits in Help menu after Shortcuts.
	linuxMenu := app.mainMenuFor("linux")
	if item := linuxMenu.ItemByID(string(keymap.CheckUpdates)); item == nil || item.Label != locales.CommandCheckUpdates()+"…" {
		t.Fatalf("missing Check for Updates in Linux Help menu: %#v", item)
	}

	b := &stubUpdaterBackend{
		avail:   sysupdater.Available,
		channel: appupdater.ChannelRelease,
		locale:  "en",
		rel: &appupdater.Release{
			Version: "0.2.0",
			Channel: appupdater.ChannelRelease,
			Notes:   "Bug fixes",
			Install: func(context.Context, func(int64, int64)) error { return nil },
		},
	}
	done := make(chan appupdater.Snapshot, 1)
	svc := appupdater.New(appupdater.Config{
		Backend: b,
		OnChange: func(snap appupdater.Snapshot) {
			app.syncUpdaterSnapshot(snap)
			if snap.Status == appupdater.StatusAvailable {
				select {
				case done <- snap:
				default:
				}
			}
		},
	})
	app.setUpdater(svc)

	// Clicking Check for Updates opens Settings -> Updates and triggers CheckNow.
	appMenu[2].Click(appMenu[2], nil)
	if !app.Shell.InSettings() {
		t.Fatal("clicking Check for Updates did not open Settings")
	}
	if q := app.Shell.FieldQuery(); !strings.Contains(q, appsettings.Updates.Key()) {
		t.Fatalf("field query = %q, want %s", q, appsettings.Updates.Key())
	}

	snap := <-done
	if snap.Available == nil || snap.Available.Version != "0.2.0" {
		t.Fatalf("check result = %+v", snap)
	}
	if err := app.routeCommand(keymap.CheckUpdates); err != nil {
		t.Fatalf("routeCommand(CheckUpdates): %v", err)
	}
}

func TestUpdaterNoticesRespectActiveViewAndTriggerActions(t *testing.T) {
	app, err := OpenAppState(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()

	b := &stubUpdaterBackend{
		avail:   sysupdater.Available,
		channel: appupdater.ChannelRelease,
		locale:  "en",
	}
	svc := appupdater.New(appupdater.Config{Backend: b})
	app.setUpdater(svc)
	tester := noticeTester(t, app.Notices)

	// While not viewing Updates, NoticeAvailable posts an interactive toast.
	app.postUpdaterNotice(appupdater.NoticeAvailable, appupdater.Snapshot{
		Status:    appupdater.StatusAvailable,
		Available: &appupdater.Release{Version: "0.3.0"},
	})
	tester.Frame()
	if !tester.HasText(locales.UpdatesAvailableTitle("0.3.0")) || !tester.HasText(locales.UpdatesButtonView()) {
		t.Fatalf("missing available toast in %v", tester.Texts())
	}
	if err := tester.Click(locales.UpdatesButtonView()); err != nil {
		t.Fatalf("click View Update toast: %v", err)
	}
	if !app.Shell.InSettings() {
		t.Fatal("View Update toast did not open Settings")
	}

	// While viewing Settings, NoticeUpToDate stays silent.
	app.Notices.Dismiss(updateNoticeID)
	tester.Frame()
	app.postUpdaterNotice(appupdater.NoticeUpToDate, appupdater.Snapshot{Status: appupdater.StatusUpToDate})
	tester.Frame()
	if tester.HasText(locales.UpdatesUpToDate()) {
		t.Fatalf("unexpected UpToDate toast while viewing settings: %v", tester.Texts())
	}

	// Returning outside Settings allows Ready sticky toast with Restart Now.
	app.Shell.ShowSettings()
	if app.Shell.InSettings() {
		t.Fatal("ShowSettings toggle did not leave Settings")
	}
	app.postUpdaterNotice(appupdater.NoticeReady, appupdater.Snapshot{
		Status:    appupdater.StatusReady,
		Available: &appupdater.Release{Version: "0.3.0"},
	})
	tester.Frame()
	if !tester.HasText(locales.UpdatesReadyTitle("0.3.0")) || !tester.HasText(locales.UpdatesButtonRestart()) {
		t.Fatalf("missing ready toast in %v", tester.Texts())
	}

	app.postUpdaterNotice(appupdater.NoticeCheckError, appupdater.Snapshot{
		Status: appupdater.StatusError,
		Err:    errors.New("timeout"),
	})
	tester.Frame()
	if !tester.HasText(locales.UpdatesCheckErrorTitle()) {
		t.Fatalf("missing error toast in %v", tester.Texts())
	}
}

func TestPreviousInstallErrorPostsStickyNotice(t *testing.T) {
	app, err := OpenAppState(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()

	tester := noticeTester(t, app.Notices)
	app.reportLastInstallError(errors.New("permission denied replacing bundle"))
	tester.Frame()
	if !tester.HasText(locales.UpdateInstallFailed()) {
		t.Fatalf("missing update install failure notice in %v", tester.Texts())
	}
	if err := tester.Click(locales.UpdatesButtonView()); err != nil {
		t.Fatalf("clicking action on install failure notice: %v", err)
	}
	if !app.Shell.InSettings() {
		t.Fatal("clicking install failure notice action did not open Settings")
	}
}

func TestUpdaterNoticesShowOnNonUpdatesSettingsSections(t *testing.T) {
	app, err := OpenAppState(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()

	tester := noticeTester(t, app.Notices)

	// Top-level Settings overview must not suppress update toasts.
	app.Shell.FindSettings("")
	app.postUpdaterNotice(appupdater.NoticeReady, appupdater.Snapshot{
		Status:    appupdater.StatusReady,
		Available: &appupdater.Release{Version: "0.4.0"},
	})
	tester.Frame()
	if !tester.HasText(locales.UpdatesReadyTitle("0.4.0")) {
		t.Fatalf("expected Ready toast on Settings overview, got %v", tester.Texts())
	}

	// Non-Updates category ($settings $in:Appearance) must not suppress update toasts.
	app.Notices.Dismiss(updateNoticeID)
	tester.Frame()
	app.Shell.FindSettings("")
	app.Shell.SetFieldQuery("$settings $in:" + appsettings.Appearance.Key())
	app.postUpdaterNotice(appupdater.NoticeCheckError, appupdater.Snapshot{
		Status: appupdater.StatusError,
		Err:    errors.New("network down"),
	})
	tester.Frame()
	if !tester.HasText(locales.UpdatesCheckErrorTitle()) {
		t.Fatalf("expected error toast on Appearance settings, got %v", tester.Texts())
	}

	// Actual Updates section suppresses redundant inline toast.
	app.Notices.Dismiss(updateNoticeID)
	tester.Frame()
	app.openUpdates()
	app.postUpdaterNotice(appupdater.NoticeUpToDate, appupdater.Snapshot{Status: appupdater.StatusUpToDate})
	tester.Frame()
	if tester.HasText(locales.UpdatesUpToDate()) {
		t.Fatalf("unexpected UpToDate toast while viewing Updates section: %v", tester.Texts())
	}
}

func TestUpdaterCallbackErrorsSurfaceNotices(t *testing.T) {
	app, err := OpenAppState(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()

	// Without a writable config directory, updater persistence/restart calls fail
	// cleanly; verify the UI callbacks surface notices rather than swallowing errors.
	b := &stubUpdaterBackend{avail: sysupdater.Available, channel: appupdater.ChannelRelease, locale: "en"}
	svc := appupdater.New(appupdater.Config{Backend: b})
	app.setUpdater(svc)

	// UpdateSkip with no available release returns an error from SkipAvailable.
	app.Settings.UpdateSkip()
	notices := app.Notices.take()
	if len(notices) == 0 || notices[0].notice.Kind != NoticeError {
		t.Fatalf("expected error notice from failing UpdateSkip, got %+v", notices)
	}

	// UpdateRestart when no update is ready surfaces an error notice.
	app.Settings.UpdateRestart()
	notices = app.Notices.take()
	if len(notices) == 0 || notices[0].notice.Kind != NoticeError {
		t.Fatalf("expected error notice from failing UpdateRestart, got %+v", notices)
	}

	// Invalid channel surfaces an error notice and preserves the previous channel.
	app.Settings.UpdateSetChannel("invalid-channel")
	notices = app.Notices.take()
	if len(notices) == 0 || notices[0].notice.Kind != NoticeError {
		t.Fatalf("expected error notice from failing UpdateSetChannel, got %+v", notices)
	}
	if got := app.Settings.Updates.Channel; got != appupdater.ChannelRelease {
		t.Fatalf("channel changed on failed SetChannel: got %q, want %q", got, appupdater.ChannelRelease)
	}
}
