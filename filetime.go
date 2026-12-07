package kmsd

import "time"

// The constants of the conversion between a FILETIME and Unix time, from
// getUnixTimeAsFileTime in kms.c. A FILETIME counts intervals of 100
// nanoseconds since 1601-01-01.
const (
	// unixToFileTime is the count of seconds from 1601-01-01 to 1970-01-01.
	unixToFileTime = 11644473600
	// ticksPerSecond is the count of FILETIME intervals in one second.
	ticksPerSecond = 10000000
)

// FileTime returns t as a FILETIME, to the second, as getUnixTimeAsFileTime
// does.
func FileTime(t time.Time) uint64 {
	return uint64((t.Unix() + unixToFileTime) * ticksPerSecond)
}

// UnixTime returns a FILETIME as seconds since 1970, as fileTimeToUnixTime
// does.
func UnixTime(ft uint64) int64 {
	return int64(ft/ticksPerSecond) - unixToFileTime
}
