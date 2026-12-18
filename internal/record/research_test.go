package record

import (
	"slices"
	"testing"
)

func TestDrawingOnAreTheEntriesNamingAReportInTheirSourcesOrTheirProgresses(t *testing.T) {
	w := newWorld(t)
	w.must(
		dec("sources", ids("R6")),
		dec(),
		exp(),
		dec("sources", ids("R6")),
		progress("", "why", "The audio moved.", "sources", ids("R6")),
	)

	var got []ID
	for _, h := range w.state().DrawingOn("R6") {
		got = append(got, h.Entry.ID)
	}

	if want := []ID{"D1", "E1", "D3"}; !slices.Equal(got, want) {
		t.Errorf("DrawingOn(R6) = %v, want %v", got, want)
	}
}

func TestDrawingOnAReportNoEntryNamesIsNone(t *testing.T) {
	w := newWorld(t)
	w.must(dec("sources", ids("R6")))

	if got := w.state().DrawingOn("R2"); len(got) != 0 {
		t.Errorf("DrawingOn(R2) = %+v, want none", got)
	}
}
