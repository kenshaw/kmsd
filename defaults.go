package kmsd

import (
	"crypto/rand"
	"time"
)

// The real clock and the real randomness. This is the one file of the
// package that reads them (D14).

func defaultNow() time.Time { return time.Now() }

var defaultRand = rand.Reader
