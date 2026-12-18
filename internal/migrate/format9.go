package migrate

// toFormat9 is the migration to format 9, which brings the commits field:
// code, config included, named only by commits, never by a path (D8c446),
// on a decision, a finding, an experiment, a progress entry and a note. It
// changes nothing but the format, so that a Ledger that knows no commits
// says to upgrade rather than refuse the field.
func toFormat9() Migration {
	return Migration{
		To: 9,
		Brings: "the commits field, on a decision, a finding, an experiment, a progress entry and a note: code, config included, is named " +
			"by its commits there, never by a path in evidence, each given by its hash, short or full, and stored in full",
		Apply: applyFormat9,
	}
}

func applyFormat9(Texts) (Change, error) {
	return Change{Did: "nothing to rewrite: format 9 adds a field, which no entry holds yet"}, nil
}
