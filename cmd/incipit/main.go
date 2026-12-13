package main

import (
	"cmp"
	"os"
	"strings"

	"github.com/caelyreth/incipit/internal/app/manifest"
	"github.com/caelyreth/incipit/internal/ui/window"
	"github.com/ekesti/etch"
)

func isDevMode() bool {
	return os.Getenv("ETCH_DEV") == "1" ||
		strings.TrimSpace(os.Getenv("ETCH_DEV_CTL")) != "" ||
		strings.TrimSpace(os.Getenv("ETCH_DEV_STATE")) != "" ||
		strings.TrimSpace(os.Getenv("ETCH_DEV_HOST")) != ""
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "version" {
		os.Stdout.WriteString(cmp.Or(etch.App.Version(), "dev") + "\n")
		return
	}
	// A development build (`go run`, `etch dev`) carries unbuilt manifests
	// beside it cleanly, so manifest.Checked runs automatically in dev.
	manifest.Checked = isDevMode()
	window.MustRun()
}
