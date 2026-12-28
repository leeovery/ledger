package migrate

// toFormat10 is the migration to format 10, which brings the read entry: a
// closing read of the whole record ran, and the day it read from (D7sv2s).
// It changes nothing but the format, so that a Ledger that knows no read
// entry says to upgrade rather than refuse the log.
func toFormat10() Migration {
	return Migration{
		To: 10,
		Brings: "the read entry, which records that a closing read of the whole record ran, and in since the day it read from, " +
			"so the summary says when the next one is due",
		Apply: applyFormat10,
	}
}

func applyFormat10(Texts) (Change, error) {
	return Change{Did: "moved the format on, and changed nothing else"}, nil
}
