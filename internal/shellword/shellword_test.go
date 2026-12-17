package shellword_test

import (
	"testing"

	"github.com/leeovery/ledger/internal/shellword"
)

func TestQuoteLeavesAPlainWordAndQuotesAnyOther(t *testing.T) {
	tests := []struct {
		in, want string
	}{
		{"Sam", "Sam"},
		{"p8nbdy", "p8nbdy"},
		{"Zoë", "Zoë"},
		{"the accountant", "'the accountant'"},
		{"Dalia Ruiz", "'Dalia Ruiz'"},
		{"O'Brien", `'O'\''Brien'`},
		{"$HOME", "'$HOME'"},
		{"a;b", "'a;b'"},
		{"", "''"},
	}
	for _, tt := range tests {
		if got := shellword.Quote(tt.in); got != tt.want {
			t.Errorf("Quote(%q) = %s, want %s", tt.in, got, tt.want)
		}
	}
}
