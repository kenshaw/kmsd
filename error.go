package kmsd

// Error is an error of this module.
//
// A sentinel error is a constant of this type, never a variable, because an
// importer can change a variable and cannot change a constant. Compare with
// errors.Is.
type Error string

// Error satisfies the error interface.
func (err Error) Error() string {
	return string(err)
}
