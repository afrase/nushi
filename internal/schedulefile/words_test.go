package schedulefile

import "testing"

func TestWords(t *testing.T) {
	tests := []struct{ in, want string }{
		{"weekdays sometime 08:00-10:00", "Weekdays, sometime 08:00 to 10:00"},
		{"daily 07:30", "Daily at 07:30"},
		{"weekends 10:00", "Weekends at 10:00"},
		{"mon,thu 17:00", "Mon and Thu at 17:00"},
		{"fri,mon,wed 7:05", "Mon, Wed and Fri at 07:05"},
		{"sun 00:00", "Sun at 00:00"},
		{"sat,sun 09:00", "Weekends at 09:00"},
		{"mon,tue,wed,thu,fri 09:00", "Weekdays at 09:00"},
		{"mon,tue,wed,thu,fri,sat,sun 09:00", "Daily at 09:00"},
		{"daily every 3h 09:00-18:00", "Daily, every 3 hours from 09:00 to 18:00"},
		{"weekdays every 1h 09:00-12:00", "Weekdays, every hour from 09:00 to 12:00"},
		{"once 2026-12-18 09:00", "Once, Fri 18 Dec 2026 at 09:00"},
	}
	for _, tt := range tests {
		w, err := ParseWhen(tt.in)
		if err != nil {
			t.Fatalf("ParseWhen(%q): %v", tt.in, err)
		}
		if got := w.Words(); got != tt.want {
			t.Errorf("ParseWhen(%q).Words() = %q, want %q", tt.in, got, tt.want)
		}
	}
	if got := (When{}).Words(); got != "" {
		t.Errorf("an empty When's words = %q", got)
	}
}
