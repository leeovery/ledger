package record

import (
	"slices"
	"testing"
)

func TestASessionFilesPathIsBuiltFromTheLayout(t *testing.T) {
	tests := []struct {
		session Session
		want    string
	}{
		{Session{Day: "2026-12-16", Person: lee}, "sessions/2026/12/16-p4tq8n.md"},
		{Session{Day: "2027-01-01", Person: dalia}, "sessions/2027/01/01-p7dxw2.md"},
	}
	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			if got := tt.session.Path(); got != tt.want {
				t.Errorf("%+v.Path() = %q, want %q", tt.session, got, tt.want)
			}
		})
	}
}

func TestParseSessionReadsAPathInTheLayout(t *testing.T) {
	got, ok := ParseSession("sessions/2026/12/16-p4tq8n.md")

	if want := (Session{Day: "2026-12-16", Person: lee}); !ok || got != want {
		t.Errorf("ParseSession(sessions/2026/12/16-p4tq8n.md) = %+v, %v; want %+v", got, ok, want)
	}
}

func TestParseSessionRefusesAPathOutsideTheLayout(t *testing.T) {
	tests := []struct {
		name string
		path string
	}{
		{"a file by its day alone, as before format 7", "sessions/2026-12-16.md"},
		{"a person by name", "sessions/2026/12/16-lee.md"},
		{"a contact's id", "sessions/2026/12/16-c7hw2d.md"},
		{"a day that isn't one", "sessions/2026/02/30-p4tq8n.md"},
		{"a day of one digit", "sessions/2026/12/6-p4tq8n.md"},
		{"no month's folder", "sessions/2026/16-p4tq8n.md"},
		{"another extension", "sessions/2026/12/16-p4tq8n.txt"},
		{"outside sessions/", "notes/2026/12/16-p4tq8n.md"},
		{"a folder deeper", "sessions/2026/12/a/16-p4tq8n.md"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got, ok := ParseSession(tt.path); ok {
				t.Errorf("ParseSession(%q) = %+v, true; want false", tt.path, got)
			}
		})
	}
}

// sam is a third person, for the session files to read.
const sam Person = "p3sxm9"

// acrossMonthsEnd are Lee's and Sam's session files over the turn of
// November: Lee's last is in November's folder, and Sam wrote on that day
// and twice in December since.
func acrossMonthsEnd() Sessions {
	return SortSessions([]Session{
		{Day: "2026-12-02", Person: sam},
		{Day: "2026-11-27", Person: lee},
		{Day: "2026-11-30", Person: sam},
		{Day: "2026-11-30", Person: lee},
		{Day: "2026-11-28", Person: sam},
		{Day: "2026-12-01", Person: sam},
	})
}

func TestToReadIsTheLatestOfOnesOwnThenWhatOthersWroteSince(t *testing.T) {
	tests := []struct {
		name string
		me   Person
		want Reading
	}{
		{
			name: "Lee, whose latest is last month's",
			me:   lee,
			want: Reading{Own: Session{Day: "2026-11-30", Person: lee}, Others: Sessions{
				{Day: "2026-11-30", Person: sam}, {Day: "2026-12-01", Person: sam}, {Day: "2026-12-02", Person: sam},
			}},
		},
		{
			name: "Sam, whom no one has written since",
			me:   sam,
			want: Reading{Own: Session{Day: "2026-12-02", Person: sam}},
		},
		{
			name: "someone with none of their own, who reads the latest day's",
			me:   dalia,
			want: Reading{Others: Sessions{{Day: "2026-12-02", Person: sam}}},
		},
		{
			name: "no one, as a machine whose person is still to join",
			me:   "",
			want: Reading{Others: Sessions{{Day: "2026-12-02", Person: sam}}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := acrossMonthsEnd().ToRead(tt.me)

			if got.Own != tt.want.Own || !slices.Equal(got.Others, tt.want.Others) {
				t.Errorf("ToRead(%s) = %+v, want %+v", tt.me, got, tt.want)
			}
		})
	}
}

func TestToReadOfNoSessionFilesIsNothing(t *testing.T) {
	if got := Sessions(nil).ToRead(lee); !got.Own.IsZero() || len(got.Others) != 0 {
		t.Errorf("ToRead(lee) of no session files = %+v, want nothing", got)
	}
}

func TestSortSessionsOrdersByDayThenPersonEachOnce(t *testing.T) {
	got := SortSessions([]Session{
		{Day: "2026-12-02", Person: lee}, {Day: "2026-12-01", Person: lee}, {Day: "2026-12-01", Person: dalia}, {Day: "2026-12-02", Person: lee},
	})

	want := Sessions{{Day: "2026-12-01", Person: lee}, {Day: "2026-12-01", Person: dalia}, {Day: "2026-12-02", Person: lee}}
	if !slices.Equal(got, want) {
		t.Errorf("SortSessions() = %+v, want %+v", got, want)
	}
}
