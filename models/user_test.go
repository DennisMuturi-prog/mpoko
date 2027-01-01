package models_test

import (
	"testing"
	"time"

	"app/models"
)

func TestAgeAtHandlesBirthdaysAndLeapDays(t *testing.T) {
	cases := []struct {
		name string
		dob  time.Time
		now  time.Time
		want int
	}{
		{
			name: "day before 18th birthday",
			dob:  time.Date(2008, time.June, 16, 0, 0, 0, 0, time.UTC),
			now:  time.Date(2026, time.June, 15, 23, 59, 59, 0, time.UTC),
			want: 17,
		},
		{
			name: "exact 18th birthday",
			dob:  time.Date(2008, time.June, 15, 0, 0, 0, 0, time.UTC),
			now:  time.Date(2026, time.June, 15, 0, 0, 0, 0, time.UTC),
			want: 18,
		},
		{
			name: "leap day birthday on feb 28 non-leap year",
			dob:  time.Date(2008, time.February, 29, 0, 0, 0, 0, time.UTC),
			now:  time.Date(2026, time.February, 28, 12, 0, 0, 0, time.UTC),
			want: 17,
		},
		{
			name: "leap day birthday on mar 1 non-leap year",
			dob:  time.Date(2008, time.February, 29, 0, 0, 0, 0, time.UTC),
			now:  time.Date(2026, time.March, 1, 12, 0, 0, 0, time.UTC),
			want: 18,
		},
		{
			name: "future date of birth clamps to zero",
			dob:  time.Date(2030, time.January, 1, 0, 0, 0, 0, time.UTC),
			now:  time.Date(2026, time.June, 15, 12, 0, 0, 0, time.UTC),
			want: 0,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := models.AgeAt(tc.dob, tc.now); got != tc.want {
				t.Errorf("AgeAt(%s, %s) = %d, want %d", tc.dob.Format(time.DateOnly), tc.now.Format(time.DateOnly), got, tc.want)
			}
		})
	}
}

func TestLatestAdultDOB(t *testing.T) {
	cases := []struct {
		name string
		now  time.Time
		want string
	}{
		{
			name: "standard calendar day",
			now:  time.Date(2026, time.June, 15, 18, 30, 0, 0, time.UTC),
			want: "2008-06-15",
		},
		{
			name: "leap day clamps to feb 28",
			now:  time.Date(2028, time.February, 29, 12, 0, 0, 0, time.UTC),
			want: "2010-02-28",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := models.LatestAdultDOB(tc.now)
			if got.Format(time.DateOnly) != tc.want {
				t.Fatalf("LatestAdultDOB(%s) = %s, want %s", tc.now.Format(time.DateOnly), got.Format(time.DateOnly), tc.want)
			}
			if age := models.AgeAt(got, tc.now); age != 18 {
				t.Errorf("AgeAt(LatestAdultDOB, now) = %d, want 18", age)
			}
			if nextDayAge := models.AgeAt(got.AddDate(0, 0, 1), tc.now); nextDayAge != 17 {
				t.Errorf("AgeAt(LatestAdultDOB+1d, now) = %d, want 17", nextDayAge)
			}
		})
	}
}
