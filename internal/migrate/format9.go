package migrate

// toFormat9 is the migration to format 9, which brings the commits field:
// code, config included, named only by commits, never by a path (D8c446),
// on a decision, a finding, an experiment, a progress entry and a note;
// and the moved entry, which follows a path or a commit an entry names to
// where it is now (D4rrfd, D9aa3p). It changes nothing but the format, so
// that a Ledger that knows neither says to upgrade rather than refuse them:
// reading an older commit through the migrations reads it so. Moving the
// working tree across it, Migrator also makes the format's one-off rewrite
// of committed lines, which needs git and a worksheet (D55v7q).
func toFormat9() Migration {
	return Migration{
		To: 9,
		Brings: "the commits field, on a decision, a finding, an experiment, a progress entry and a note: code, config included, is named " +
			"by its commits there, never by a path in evidence, each given by its hash, short or full, and stored in full; " +
			"and the moved entry, which records that a path evidence names, a folder's or a file's, moved to another or became a research report, " +
			"or that a commit was rewritten as another, so every read follows it there",
		Apply: applyFormat9,
	}
}

func applyFormat9(Texts) (Change, error) {
	return Change{Did: "moved the format on alone: only ledger migrate rewrites committed lines, once"}, nil
}
