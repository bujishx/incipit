package shell

import (
	"testing"
	"time"
)

func TestWhenFormatsAllTiersAcrossLocales(t *testing.T) {
	t.Parallel()
	// Saturday, Dec 12, 2026 at 15:00 local time.
	now := time.Date(2026, 12, 12, 15, 0, 0, 0, time.Local)
	cases := []struct {
		name string
		at   time.Time
		want map[string]string
	}{
		{
			name: "zero",
			at:   time.Time{},
			want: map[string]string{"en": "", "ja": "", "zh-Hans": "", "zh-Hant": ""},
		},
		{
			name: "today_afternoon",
			at:   time.Date(2026, 12, 12, 14, 20, 0, 0, time.Local),
			want: map[string]string{
				"en":      "14:20",
				"ja":      "14:20",
				"zh-Hans": "14:20",
				"zh-Hant": "14:20",
			},
		},
		{
			name: "today_morning",
			at:   time.Date(2026, 12, 12, 9, 5, 0, 0, time.Local),
			want: map[string]string{
				"en":      "09:05",
				"ja":      "09:05",
				"zh-Hans": "09:05",
				"zh-Hant": "09:05",
			},
		},
		{
			name: "yesterday_evening",
			at:   time.Date(2026, 12, 11, 21, 5, 0, 0, time.Local),
			want: map[string]string{
				"en":      "Yesterday 21:05",
				"ja":      "昨日 21:05",
				"zh-Hans": "昨天 21:05",
				"zh-Hant": "昨天 21:05",
			},
		},
		{
			name: "yesterday_morning",
			at:   time.Date(2026, 12, 11, 8, 30, 0, 0, time.Local),
			want: map[string]string{
				"en":      "Yesterday 08:30",
				"ja":      "昨日 08:30",
				"zh-Hans": "昨天 08:30",
				"zh-Hant": "昨天 08:30",
			},
		},
		{
			name: "this_week_wednesday",
			at:   time.Date(2026, 12, 9, 14, 20, 0, 0, time.Local),
			want: map[string]string{
				"en":      "Wed 14:20",
				"ja":      "水曜 14:20",
				"zh-Hans": "周三 14:20",
				"zh-Hant": "週三 14:20",
			},
		},
		{
			name: "this_week_sunday_morning",
			at:   time.Date(2026, 12, 6, 9, 15, 0, 0, time.Local),
			want: map[string]string{
				"en":      "Sun 09:15",
				"ja":      "日曜 09:15",
				"zh-Hans": "周日 09:15",
				"zh-Hant": "週日 09:15",
			},
		},
		{
			name: "this_week_sunday_evening",
			at:   time.Date(2026, 12, 6, 20, 40, 0, 0, time.Local),
			want: map[string]string{
				"en":      "Sun 20:40",
				"ja":      "日曜 20:40",
				"zh-Hans": "周日 20:40",
				"zh-Hant": "週日 20:40",
			},
		},
		{
			name: "seven_days_ago_same_year",
			at:   time.Date(2026, 12, 5, 14, 20, 0, 0, time.Local),
			want: map[string]string{
				"en":      "Dec 5",
				"ja":      "12月5日",
				"zh-Hans": "12月5日",
				"zh-Hant": "12月5日",
			},
		},
		{
			name: "earlier_same_year",
			at:   time.Date(2026, 12, 3, 14, 20, 0, 0, time.Local),
			want: map[string]string{
				"en":      "Dec 3",
				"ja":      "12月3日",
				"zh-Hans": "12月3日",
				"zh-Hant": "12月3日",
			},
		},
		{
			name: "previous_year",
			at:   time.Date(2025, 12, 3, 14, 20, 0, 0, time.Local),
			want: map[string]string{
				"en":      "Dec 3, 2025",
				"ja":      "2025年12月3日",
				"zh-Hans": "2025年12月3日",
				"zh-Hant": "2025年12月3日",
			},
		},
	}

	for _, lang := range []string{"en", "ja", "zh-Hans", "zh-Hant"} {
		t.Run(lang, func(t *testing.T) {
			for _, tc := range cases {
				if got := whenIn(lang, tc.at, now); got != tc.want[lang] {
					t.Errorf("%s: whenIn(%q, %v, %v) = %q, want %q", tc.name, lang, tc.at, now, got, tc.want[lang])
				}
			}
		})
	}
}

func TestWhenDistinguishesTimesOnTheSameDay(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 12, 18, 0, 0, 0, time.Local)
	for _, lang := range []string{"en", "ja", "zh-Hans", "zh-Hant"} {
		t.Run(lang, func(t *testing.T) {
			for _, day := range []struct {
				name string
				a, b time.Time
			}{
				{
					name: "today",
					a:    time.Date(2026, 12, 12, 9, 10, 0, 0, time.Local),
					b:    time.Date(2026, 12, 12, 16, 45, 0, 0, time.Local),
				},
				{
					name: "yesterday",
					a:    time.Date(2026, 12, 11, 10, 15, 0, 0, time.Local),
					b:    time.Date(2026, 12, 11, 21, 5, 0, 0, time.Local),
				},
				{
					name: "same_weekday_this_week",
					a:    time.Date(2026, 12, 6, 9, 15, 0, 0, time.Local),
					b:    time.Date(2026, 12, 6, 20, 40, 0, 0, time.Local),
				},
			} {
				if ga, gb := whenIn(lang, day.a, now), whenIn(lang, day.b, now); ga == gb {
					t.Errorf("%s: whenIn(%q, %v) == whenIn(%q, %v) == %q, want distinct times", day.name, lang, day.a, lang, day.b, ga)
				}
			}
		})
	}
}

func TestWhenYearAndMidnightBoundaries(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		at   time.Time
		now  time.Time
		want map[string]string
	}{
		{
			name: "yesterday_across_new_year",
			at:   time.Date(2026, 12, 31, 23, 45, 0, 0, time.Local),
			now:  time.Date(2027, 1, 1, 0, 10, 0, 0, time.Local),
			want: map[string]string{
				"en":      "Yesterday 23:45",
				"ja":      "昨日 23:45",
				"zh-Hans": "昨天 23:45",
				"zh-Hant": "昨天 23:45",
			},
		},
		{
			name: "weekday_across_new_year",
			at:   time.Date(2026, 12, 30, 14, 20, 0, 0, time.Local),
			now:  time.Date(2027, 1, 2, 10, 0, 0, 0, time.Local),
			want: map[string]string{
				"en":      "Wed 14:20",
				"ja":      "水曜 14:20",
				"zh-Hans": "周三 14:20",
				"zh-Hant": "週三 14:20",
			},
		},
		{
			name: "seven_days_ago_across_new_year",
			at:   time.Date(2026, 12, 26, 14, 20, 0, 0, time.Local),
			now:  time.Date(2027, 1, 2, 10, 0, 0, 0, time.Local),
			want: map[string]string{
				"en":      "Dec 26, 2026",
				"ja":      "2026年12月26日",
				"zh-Hans": "2026年12月26日",
				"zh-Hant": "2026年12月26日",
			},
		},
		{
			name: "midnight_rollover_is_yesterday",
			at:   time.Date(2026, 12, 11, 23, 55, 0, 0, time.Local),
			now:  time.Date(2026, 12, 12, 0, 5, 0, 0, time.Local),
			want: map[string]string{
				"en":      "Yesterday 23:55",
				"ja":      "昨日 23:55",
				"zh-Hans": "昨天 23:55",
				"zh-Hant": "昨天 23:55",
			},
		},
	}

	for _, lang := range []string{"en", "ja", "zh-Hans", "zh-Hant"} {
		t.Run(lang, func(t *testing.T) {
			for _, tc := range cases {
				if got := whenIn(lang, tc.at, tc.now); got != tc.want[lang] {
					t.Errorf("%s: whenIn(%q, %v, %v) = %q, want %q", tc.name, lang, tc.at, tc.now, got, tc.want[lang])
				}
			}
		})
	}
}
