package kmd

import (
	"bytes"
	"encoding/binary"
	"errors"
	"reflect"
	"testing"
)

// TestTheEmbeddedDatabaseReads checks the embedded database: the counts of
// its header and a few values that the policy reads. The database of vlmcsd
// has 29 KMS items and 202 SKUs. D24 adds 2 and 28, and D25 adds 3 and 6.
func TestTheEmbeddedDatabaseReads(t *testing.T) {
	t.Parallel()
	db := Default()
	if db.MajorVer != 2 || len(db.CSVLKs) != 6 || len(db.Apps) != 3 || len(db.KMSItems) != 34 || len(db.SKUs) != 236 || len(db.HostBuilds) != 6 {
		t.Fatalf("got version %d and counts %d, %d, %d, %d, %d", db.MajorVer, len(db.CSVLKs), len(db.Apps), len(db.KMSItems), len(db.SKUs), len(db.HostBuilds))
	}
	if c := db.CSVLKs[0]; c.IniName != "Windows" || c.EPID == "" || c.GroupID != 206 {
		t.Errorf("CSVLK 0 is %+v", c)
	}
	if b := db.HostBuilds[0]; b.BuildNumber != 17763 || b.PlatformID != 3612 {
		t.Errorf("host build 0 is %+v", b)
	}
	if db.Apps[0].Name != "Windows" || db.Name(db.Apps[0].GUID) != "Windows" {
		t.Errorf("application 0 is %+v", db.Apps[0])
	}
	for i, want := range map[int]string{28: "Office 2019", 29: "Office 2021", 30: "Office 2024"} {
		if k := db.KMSItems[i]; k.Name != want || k.AppIndex != 2 || k.EPIDIndex != 5 || db.Name(k.GUID) != want {
			t.Errorf("KMS item %d is %+v, and want %s", i, k, want)
		}
	}
	for i, want := range map[int]string{0: "Windows Server 2019", 31: "Windows Server 2022", 32: "Windows Server 2025"} {
		if k := db.KMSItems[i]; k.Name != want || k.AppIndex != 0 || k.EPIDIndex != 0 || k.NCountPolicy != 5 || db.Name(k.GUID) != want {
			t.Errorf("KMS item %d is %+v, and want %s", i, k, want)
		}
	}
	if s := db.SKUs[235]; s.Name != "Windows 11 SE" || s.KMSIndex != 6 || db.KMSItems[6].Name != "Windows 10 2015 (Volume)" {
		t.Errorf("SKU 235 is %+v", s)
	}
}

// TestEveryCheckRefuses breaks the embedded file in each way that Parse
// checks, and expects ErrFormat for each.
func TestEveryCheckRefuses(t *testing.T) {
	t.Parallel()
	le := binary.LittleEndian
	for _, c := range []struct {
		name  string
		spoil func(b []byte) []byte
	}{
		{"empty", func([]byte) []byte { return nil }},
		{"short", func(b []byte) []byte { return b[:sizeofHeader-1] }},
		{"no zero at the end", func(b []byte) []byte { b[len(b)-1] = 1; return b }},
		{"magic", func(b []byte) []byte { b[0] = 'X'; return b }},
		{"version", func(b []byte) []byte { le.PutUint16(b[6:], 3); return b }},
		{"no CSVLK", func(b []byte) []byte { b[8] = 0; return b }},
		{"negative count", func(b []byte) []byte { le.PutUint32(b[12:], 0xffffffff); return b }},
		{"too many products", func(b []byte) []byte { le.PutUint32(b[20:], 1000); return b }},
		{"list outside the file", func(b []byte) []byte { le.PutUint64(b[40:], uint64(len(b))-8); return b }},
		{"ePID outside the file", func(b []byte) []byte { le.PutUint64(b[headerSize:], uint64(len(b))); return b }},
		{"name outside the file", func(b []byte) []byte {
			off := le.Uint64(b[32:])
			le.PutUint64(b[off+16:], 1<<40)
			return b
		}},
		{"application index", func(b []byte) []byte {
			off := le.Uint64(b[40:])
			b[off+24] = 200
			return b
		}},
		{"KMS index", func(b []byte) []byte {
			off := le.Uint64(b[48:])
			b[off+25] = 200
			return b
		}},
		{"CSVLK index", func(b []byte) []byte {
			off := le.Uint64(b[40:])
			b[off+30] = 200
			return b
		}},
		{"host build name", func(b []byte) []byte {
			off := le.Uint64(b[56:])
			le.PutUint64(b[off:], uint64(len(b)))
			return b
		}},
	} {
		b := c.spoil(bytes.Clone(defaultData))
		if _, err := Parse(b); !errors.Is(err, ErrFormat) {
			t.Errorf("%s: got %v, and want ErrFormat", c.name, err)
		}
	}
}

// FuzzParse feeds any bytes to the reader, which must never panic (D15).
// Encode must write each database that Parse accepts, and Parse must read
// the result back as the same database.
func FuzzParse(f *testing.F) {
	f.Add(defaultData)
	f.Add(defaultData[:sizeofHeader])
	f.Fuzz(func(t *testing.T, b []byte) {
		db, err := Parse(b)
		if err != nil {
			return
		}
		if len(db.CSVLKs) == 0 {
			t.Fatal("a database with no CSVLK was accepted")
		}
		enc, err := Encode(db)
		if err != nil {
			t.Fatalf("encoding a database that Parse accepted: %v", err)
		}
		again, err := Parse(enc)
		if err != nil {
			t.Fatalf("reading what Encode wrote: %v", err)
		}
		if !reflect.DeepEqual(again, db) {
			t.Fatal("the database changed in a round trip")
		}
	})
}
