package crypt

// Aliases let the external tests match the package's own errors.
var (
	ErrIDTaken   = errIDTaken
	ErrEmptyRing = errEmptyRing
	ErrNoSecret  = errNoSecret
)

// Align lets the external tests check the diff that aligns a file's lines
// with those git stored.
var Align = align
