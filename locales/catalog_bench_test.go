package locales

import (
	"strings"
	"testing"
	"time"

	"ekesti.dev/etch/i18n"
)

var (
	benchSink    string
	benchIntSink int
	benchTime    = time.Date(2026, time.May, 18, 14, 30, 0, 0, time.UTC)
	benchLangs   = []string{"en", "ja", "zh-Hans", "zh-Hant"}
	benchPref    = []string{"zh-TW"}
)

func BenchmarkStaticLookup(b *testing.B) {
	msgs := In("zh-Hans")
	b.ReportAllocs()
	for b.Loop() {
		benchSink = msgs.Untitled()
	}
}

func BenchmarkFormattedMessage(b *testing.B) {
	msgs := In("zh-Hans")
	b.ReportAllocs()
	for b.Loop() {
		benchSink = msgs.Downloading("Noto Serif", "42")
	}
}

func BenchmarkPluralMessageEn(b *testing.B) {
	msgs := In("en")
	b.ReportAllocs()
	for b.Loop() {
		benchSink = msgs.Words(5, "5")
	}
}

func BenchmarkPluralMessageZh(b *testing.B) {
	msgs := In("zh-Hans")
	b.ReportAllocs()
	for b.Loop() {
		benchSink = msgs.Words(5, "5")
	}
}

func BenchmarkSelectMessage(b *testing.B) {
	msgs := In("en")
	b.ReportAllocs()
	for b.Loop() {
		benchSink = msgs.QueryTagIs("yes", "work")
	}
}

func BenchmarkDynamicPhrase(b *testing.B) {
	resolve := func(arg string) string {
		return "{" + strings.ReplaceAll(arg, "_", ".") + "}"
	}
	b.ReportAllocs()
	for b.Loop() {
		s, _ := FormatWith("zh-Hans", "policiesCoreDescription", resolve)
		benchSink = s
	}
}

func BenchmarkFormatDate(b *testing.B) {
	opts := i18n.DateOptions{Skeleton: "yMMMEdHm"}
	b.ReportAllocs()
	for b.Loop() {
		benchSink = i18n.FormatDate("zh-Hans", benchTime, opts)
	}
}

func BenchmarkFormatRelativeTimeAuto(b *testing.B) {
	opts := i18n.RelativeTimeOptions{Auto: true}
	b.ReportAllocs()
	for b.Loop() {
		benchSink = i18n.FormatRelativeTime("zh-Hans", -1, i18n.RelativeDay, opts)
	}
}

func BenchmarkFormatRelativeTimeNumeric(b *testing.B) {
	opts := i18n.RelativeTimeOptions{}
	b.ReportAllocs()
	for b.Loop() {
		benchSink = i18n.FormatRelativeTime("zh-Hans", -3, i18n.RelativeDay, opts)
	}
}

func BenchmarkFormatNumber(b *testing.B) {
	opts := i18n.NumberOptions{}
	b.ReportAllocs()
	for b.Loop() {
		benchSink = i18n.FormatNumber("en", 123456.5, opts)
	}
}

func BenchmarkLocaleMatch(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		benchSink = i18n.Match(benchPref, benchLangs)
	}
}

func BenchmarkStartupResolve(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		benchIntSink = i18n.ResolveIndex("zh-Hans", Languages())
	}
}
