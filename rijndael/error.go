package rijndael

// Error is an error of this package. It is a string type, so that each
// sentinel is a constant that no importer can change.
type Error string

// Error satisfies the error interface.
func (err Error) Error() string { return string(err) }

// ErrKeySize is the error for a key that is not 16 or 20 bytes long, or a V6
// key that is not 16 bytes long.
const ErrKeySize Error = "the key size is not supported"
