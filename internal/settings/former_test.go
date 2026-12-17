package settings

import "testing"

func TestDropFormerTakesOutTheOwnerAndPeopleKeepingEveryOtherLine(t *testing.T) {
	text := "# Ledger\nformat = 6\nowner = \"Lee\" # the owner\npeople = [\"Dalia\", \"counsel\"]\nencrypt = true\n\n[page_limits]\n\".ledger/now.md\" = 60\n"

	got, err := DropFormer([]byte(text))

	want := "# Ledger\nformat = 6\nencrypt = true\n\n[page_limits]\n\".ledger/now.md\" = 60\n"
	if err != nil || string(got) != want {
		t.Fatalf("DropFormer() = %q, %v; want %q", got, err, want)
	}
}

func TestDropFormerRefusesPeopleOverSeveralLines(t *testing.T) {
	text := "format = 6\nowner = \"Lee\"\npeople = [\n  \"Dalia\",\n]\n"

	_, err := DropFormer([]byte(text))

	want := `.ledger.toml: owner and people aren't each on a line of their own, as people = ["Dalia"], so they can't be moved: put each on one line, then run ledger migrate again`
	if err == nil || err.Error() != want {
		t.Errorf("DropFormer() error = %v, want %q", err, want)
	}
}
