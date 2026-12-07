package kmsd

import "fmt"

// Error is an error of this module. It is a string type, so that each
// sentinel is a constant that no importer can change. Compare with errors.Is.
type Error string

// Error satisfies the error interface.
func (err Error) Error() string { return string(err) }

// Errors.
const (
	// ErrGUID is the error for text that is not a GUID.
	ErrGUID Error = "the text is not a GUID"
	// ErrShort is the error for a message that is shorter than its format.
	ErrShort Error = "the message is too short"
	// ErrVersion is the error for a protocol version that is not 4, 5 or 6.
	ErrVersion Error = "the protocol version is not supported"
	// ErrEPID is the error for an ePID that does not fit in a response.
	ErrEPID Error = "the ePID is longer than 63 characters"
	// ErrPadding is the error for a response whose CBC padding is wrong.
	ErrPadding Error = "the padding of the response is wrong"
	// ErrDatabase is the error for a product database that cannot answer.
	ErrDatabase Error = "the product database has no CSVLK"
	// ErrNoHostBuild is the error for a random ePID from a product database
	// that holds no host build.
	ErrNoHostBuild Error = "the product database has no host build"
)

// HRESULT is a status code of Windows. A server sends one to the client in
// place of a response when it refuses a request.
type HRESULT uint32

// The codes that the policy of kms.c returns.
const (
	// ErrInvalidData is 0x8007000D, the code for a request that the server
	// cannot read.
	ErrInvalidData HRESULT = 0x8007000D
	// ErrTimestamp is 0xC004F06C, the code for a client whose time differs
	// from the time of the server by more than 4 hours.
	ErrTimestamp HRESULT = 0xC004F06C
	// ErrProduct is 0xC004F042, the code for a product that the server
	// refuses to activate.
	ErrProduct HRESULT = 0xC004F042
)

// Error satisfies the error interface.
func (h HRESULT) Error() string {
	return fmt.Sprintf("the KMS server returned 0x%08X", uint32(h))
}
