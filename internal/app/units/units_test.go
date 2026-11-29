// SPDX-License-Identifier: GPL-2.0-only

package units

import (
	"testing"
	"time"
)

func TestBytes(t *testing.T) {
	tests := []struct {
		n    uint64
		want string
	}{
		{0, "0 B"}, {999, "999 B"}, {1000, "1.0 kB"}, {1049, "1.0 kB"}, {1050, "1.1 kB"},
		{999_949, "999.9 kB"}, {999_950, "1.0 MB"}, {1_500_000, "1.5 MB"}, {80_000_000, "80.0 MB"},
		{2_300_000_000, "2.3 GB"}, {1_000_000_000_000, "1.0 TB"}, {^uint64(0), "18.4 EB"},
	}
	for _, tt := range tests {
		if got := Bytes(tt.n); got != tt.want {
			t.Errorf("Bytes(%d) = %q, want %q", tt.n, got, tt.want)
		}
	}
}

func TestRate(t *testing.T) {
	tests := []struct {
		rate float64
		want string
	}{
		{0, "0 B/s"}, {-5, "0 B/s"}, {999.4, "999 B/s"}, {999.6, "1.0 kB/s"}, {80_000, "80.0 kB/s"}, {1_200_000, "1.2 MB/s"},
	}
	for _, tt := range tests {
		if got := Rate(tt.rate); got != tt.want {
			t.Errorf("Rate(%v) = %q, want %q", tt.rate, got, tt.want)
		}
	}
}

func TestDuration(t *testing.T) {
	tests := []struct {
		d    time.Duration
		want string
	}{
		{0, "00:00:00"}, {-time.Second, "00:00:00"}, {5 * time.Second, "00:00:05"}, {59 * time.Second, "00:00:59"},
		{60 * time.Second, "00:01:00"}, {time.Hour + 2*time.Minute + 3*time.Second, "01:02:03"},
		{24*time.Hour - time.Second, "23:59:59"}, {24 * time.Hour, "1 day 00:00:00"},
		{2*24*time.Hour + 3*time.Hour + 4*time.Minute + 5*time.Second, "2 days 03:04:05"},
		{1500 * time.Millisecond, "00:00:01"},
	}
	for _, tt := range tests {
		if got := Duration(tt.d); got != tt.want {
			t.Errorf("Duration(%v) = %q, want %q", tt.d, got, tt.want)
		}
	}
}

func TestCount(t *testing.T) {
	tests := []struct {
		n    uint64
		want string
	}{
		{0, "0"}, {999, "999"}, {1000, "1,000"}, {1_234_567, "1,234,567"}, {100_000, "100,000"},
	}
	for _, tt := range tests {
		if got := Count(tt.n); got != tt.want {
			t.Errorf("Count(%d) = %q, want %q", tt.n, got, tt.want)
		}
	}
}

func TestAgo(t *testing.T) {
	now := time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		then time.Time
		want string
	}{
		{time.Time{}, "never"},
		{now.Add(-30 * time.Second), "just now"},
		{now.Add(time.Minute), "just now"},
		{now.Add(-5 * time.Minute), "5 min ago"},
		{now.Add(-90 * time.Minute), "1 hour ago"},
		{now.Add(-3 * time.Hour), "3 hours ago"},
		{now.Add(-30 * time.Hour), "1 day ago"},
		{now.Add(-2 * 24 * time.Hour), "2 days ago"},
		{now.Add(-29 * 24 * time.Hour), "29 days ago"},
		{now.Add(-23 * 24 * time.Hour * 1), "23 days ago"},
		{time.Date(2026, 10, 2, 9, 0, 0, 0, time.UTC), "2026-10-02"},
	}
	for _, tt := range tests {
		if got := Ago(now, tt.then); got != tt.want {
			t.Errorf("Ago(%v) = %q, want %q", tt.then, got, tt.want)
		}
	}
}
