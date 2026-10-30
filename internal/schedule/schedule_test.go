package schedule

import (
	"testing"
	"time"
)

func TestNext(t *testing.T) {
	from := time.Date(2026, 10, 30, 14, 0, 0, 0, time.Local)
	cases := []struct {
		code string
		want time.Time
	}{
		{"1h", from.Add(time.Hour)},
		{"6h", from.Add(6 * time.Hour)},
		{"daily@15:30", time.Date(2026, 10, 30, 15, 30, 0, 0, time.Local)},
		{"daily@03:00", time.Date(2026, 10, 31, 3, 0, 0, 0, time.Local)},  // 今天已过 → 明天
		{"daily@14:00", time.Date(2026, 10, 31, 14, 0, 0, 0, time.Local)}, // 恰好等于当前 → 明天
	}
	for _, c := range cases {
		got, err := Next(c.code, from)
		if err != nil || got == nil || !got.Equal(c.want) {
			t.Errorf("Next(%q) = %v, %v; want %v", c.code, got, err, c.want)
		}
	}
	if got, err := Next("manual", from); got != nil || err != nil {
		t.Errorf("manual = %v, %v", got, err)
	}
	for _, bad := range []string{"", "2h", "daily@3:00", "daily@24:00", "daily@12:60", "weekly"} {
		if err := Validate(bad); err == nil {
			t.Errorf("Validate(%q) should fail", bad)
		}
	}
}
