package client

import (
	"crypto/rand"
	"time"
)

// The real clock and the real randomness. This is the one file of the
// package that reads them (D14).

var defaultRand = rand.Reader

func defaultNow() time.Time { return time.Now() }

func deadline(d time.Duration) time.Time { return time.Now().Add(d) }
