package model

import (
	"testing"
	"time"
)

func TestParseAt(t *testing.T) {
	loc := time.FixedZone("Test", 2*60*60)
	now := time.Date(2026, 12, 5, 10, 0, 0, 0, loc)

	tests := []struct {
		name    string
		input   string
		want    time.Time
		wantErr bool
	}{
		{name: "empty is now", input: "", want: now},
		{name: "now", input: "now", want: now},
		{name: "rfc3339", input: "2026-12-05T02:14:00Z", want: time.Date(2026, 12, 5, 2, 14, 0, 0, time.UTC)},
		{name: "rfc3339 nano", input: "2026-12-05T02:14:00.5Z", want: time.Date(2026, 12, 5, 2, 14, 0, int(500*time.Millisecond), time.UTC)},
		{name: "clock today", input: "14:05", want: time.Date(2026, 12, 5, 14, 5, 0, 0, loc)},
		{name: "clock with seconds", input: "14:05:09", want: time.Date(2026, 12, 5, 14, 5, 9, 0, loc)},
		{name: "single digit hour", input: "2:05", want: time.Date(2026, 12, 5, 2, 5, 0, 0, loc)},
		{name: "duration ago", input: "40m", want: now.Add(-40 * time.Minute)},
		{name: "compound duration", input: "1h30m", want: now.Add(-(time.Hour + 30*time.Minute))},
		{name: "zero duration", input: "0s", want: now},
		{name: "bad word", input: "yesterday", wantErr: true},
		{name: "bad clock", input: "14:99", wantErr: true},
		{name: "bad hour", input: "25:00", wantErr: true},
		{name: "negative duration", input: "-5m", wantErr: true},
		{name: "bare number", input: "40", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseAt(tt.input, now)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("ParseAt(%q) err = nil, want error", tt.input)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseAt(%q) err = %v", tt.input, err)
			}
			if !got.Equal(tt.want) {
				t.Fatalf("ParseAt(%q) = %s, want %s", tt.input, got.Format(time.RFC3339Nano), tt.want.Format(time.RFC3339Nano))
			}
		})
	}
}

func TestWindowContains(t *testing.T) {
	at := time.Date(2026, 12, 5, 2, 14, 0, 0, time.UTC)
	w := NewWindow(at, 2*time.Hour, 15*time.Minute)
	if !w.Contains(at) {
		t.Fatal("incident instant should be inside")
	}
	if !w.Contains(w.Start) || !w.Contains(w.End) {
		t.Fatal("endpoints should be inside")
	}
	if w.Contains(w.Start.Add(-time.Second)) || w.Contains(w.End.Add(time.Second)) {
		t.Fatal("outside the window should be excluded")
	}
	if w.Contains(time.Time{}) {
		t.Fatal("zero time should be excluded")
	}
}

func TestFormatDuration(t *testing.T) {
	cases := map[time.Duration]string{
		2 * time.Hour:              "2h",
		15 * time.Minute:           "15m",
		time.Hour + 30*time.Minute: "1h30m",
		90 * time.Second:           "1m30s",
	}
	for in, want := range cases {
		if got := FormatDuration(in); got != want {
			t.Errorf("FormatDuration(%s) = %q, want %q", in, got, want)
		}
	}
}

func TestRefString(t *testing.T) {
	r := Ref{Kind: "Deployment", Namespace: "shop", Name: "checkout"}
	if got := r.String(); got != "deployment/shop/checkout" {
		t.Fatalf("got %q", got)
	}
}
