// Package kmd reads and writes the product database of vlmcsd, the format of
// the file vlmcsd.kmd, and embeds the database of kmsd (D16). Parse ports
// loadKmsData in helpers.c.
//
// vlmcsd.kmd is copied as it is from etc/vlmcsd.kmd of vlmcsd at the
// reference commit, as D18 permits. kmsd.kmd is vlmcsd.kmd with the entries
// for Office 2021 and Office 2024 at the end of its lists (D24).
// TestTheEmbeddedDatabaseIsCurrent writes it.
package kmd

import (
	"bytes"
	_ "embed"
	"encoding/binary"
	"fmt"

	"github.com/kenshaw/kmsd"
)

//go:embed kmsd.kmd
var defaultData []byte

// Error is an error of this package. It is a string type, so that each
// sentinel is a constant that no importer can change.
type Error string

// Error satisfies the error interface.
func (err Error) Error() string { return string(err) }

// ErrFormat is the error for a file that is not a product database in the
// format that kmsd reads.
const ErrFormat Error = "the file is not a product database of version 2"

// The layout of the format, from kms.h. Every number is little endian.
const (
	// magic is the value of Magic in VlmcsdHeader_t.
	magic = "KMD\x00"
	// majorVersion is the only MajorVer that loadKmsData accepts.
	majorVersion = 2
	// headerSize is the size of VlmcsdHeader_t without its CSVLKs.
	headerSize = 72
	// csvlkSize is sizeof(CsvlkData_t).
	csvlkSize = 32
	// itemSize is sizeof(VlmcsdData_t).
	itemSize = 32
	// hostBuildSize is sizeof(HostBuild_t).
	hostBuildSize = 32
	// sizeofHeader is sizeof(VlmcsdHeader_t), which holds one CSVLK.
	sizeofHeader = headerSize + csvlkSize
)

// Default returns the database that kmsd embeds, which is the one of the
// reference commit with the entries of D24. Each call returns a new copy, which the caller owns.
func Default() *kmsd.Database {
	db, err := Parse(defaultData)
	if err != nil {
		panic(fmt.Sprintf("kmd: reading the embedded database: %v", err))
	}
	return db
}

// Parse reads a product database. It checks the magic, the version, every
// count and every offset before it reads through them, so that no input can
// make it read outside b.
func Parse(b []byte) (*kmsd.Database, error) {
	le := binary.LittleEndian
	size := len(b)
	if size < sizeofHeader {
		return nil, fmt.Errorf("reading a database of %d bytes: %w", size, ErrFormat)
	}
	// loadKmsData needs the last byte to be zero, so that every string ends.
	if b[size-1] != 0 {
		return nil, fmt.Errorf("reading a database that does not end in a zero: %w", ErrFormat)
	}
	if string(b[0:4]) != magic {
		return nil, fmt.Errorf("reading the magic %q: %w", b[0:4], ErrFormat)
	}
	db := &kmsd.Database{
		MinorVer: le.Uint16(b[4:]),
		MajorVer: le.Uint16(b[6:]),
		Flags:    b[9],
	}
	if db.MajorVer != majorVersion {
		return nil, fmt.Errorf("reading the version %d.%d: %w", db.MajorVer, db.MinorVer, ErrFormat)
	}
	csvlks := int(b[8])
	counts := make([]int, 5)
	offsets := make([]uint64, 5)
	for i := range counts {
		c := int32(le.Uint32(b[12+4*i:]))
		if c < 0 {
			return nil, fmt.Errorf("reading the count %d of list %d: %w", c, i, ErrFormat)
		}
		counts[i] = int(c)
		offsets[i] = le.Uint64(b[32+8*i:])
	}
	apps, kms, skus, builds := counts[0], counts[1], counts[2], counts[3]
	total := apps + kms + skus
	if headerSize+csvlks*csvlkSize > size || uint64(sizeofHeader)+uint64(total)*itemSize >= uint64(size) {
		return nil, fmt.Errorf("reading %d CSVLKs and %d products from %d bytes: %w", csvlks, total, size, ErrFormat)
	}
	if csvlks == 0 {
		return nil, fmt.Errorf("reading a database with no CSVLK: %w", ErrFormat)
	}

	for i := range csvlks {
		p := b[headerSize+i*csvlkSize:]
		epid, err := cstring(b, le.Uint64(p))
		if err != nil {
			return nil, fmt.Errorf("reading the ePID of CSVLK %d: %w", i, err)
		}
		// The INI name and the full name follow the ePID, as getNextString
		// in kms.c reads them.
		next := le.Uint64(p) + uint64(len(epid)) + 1
		ini, err := cstring(b, next)
		if err != nil {
			return nil, fmt.Errorf("reading the name of CSVLK %d: %w", i, err)
		}
		name, err := cstring(b, next+uint64(len(ini))+1)
		if err != nil {
			return nil, fmt.Errorf("reading the full name of CSVLK %d: %w", i, err)
		}
		db.CSVLKs = append(db.CSVLKs, kmsd.CSVLK{
			EPID:             epid,
			IniName:          ini,
			Name:             name,
			ReleaseDate:      int64(le.Uint64(p[8:])),
			GroupID:          le.Uint32(p[16:]),
			MinKeyID:         le.Uint32(p[20:]),
			MaxKeyID:         le.Uint32(p[24:]),
			MinActiveClients: p[28],
		})
	}

	lists := []*[]kmsd.Product{&db.Apps, &db.KMSItems, &db.SKUs}
	for l, list := range lists {
		items, err := table(b, offsets[l], counts[l], itemSize)
		if err != nil {
			return nil, fmt.Errorf("reading product list %d: %w", l, err)
		}
		for i := range counts[l] {
			p := items[i*itemSize:]
			name, err := cstring(b, le.Uint64(p[16:]))
			if err != nil {
				return nil, fmt.Errorf("reading the name of product %d of list %d: %w", i, l, err)
			}
			item := kmsd.Product{
				Name:            name,
				AppIndex:        p[24],
				KMSIndex:        p[25],
				ProtocolVersion: p[26],
				NCountPolicy:    p[27],
				IsRetail:        p[28] != 0,
				IsPreview:       p[29] != 0,
				EPIDIndex:       p[30],
			}
			copy(item.GUID[:], p[0:16])
			if (apps != 0 && int(item.AppIndex) >= apps) || int(item.KMSIndex) >= kms {
				return nil, fmt.Errorf("reading product %d of list %d, whose index is outside its list: %w", i, l, ErrFormat)
			}
			// vlmcsd does not check this index, and a wrong one reads past
			// the CSVLKs.
			if int(item.EPIDIndex) >= csvlks {
				return nil, fmt.Errorf("reading product %d of list %d, whose CSVLK %d is not there: %w", i, l, item.EPIDIndex, ErrFormat)
			}
			*list = append(*list, item)
		}
	}

	items, err := table(b, offsets[3], builds, hostBuildSize)
	if err != nil {
		return nil, fmt.Errorf("reading the host builds: %w", err)
	}
	for i := range builds {
		p := items[i*hostBuildSize:]
		name, err := cstring(b, le.Uint64(p))
		if err != nil {
			return nil, fmt.Errorf("reading the name of host build %d: %w", i, err)
		}
		db.HostBuilds = append(db.HostBuilds, kmsd.HostBuild{
			DisplayName: name,
			ReleaseDate: int64(le.Uint64(p[8:])),
			BuildNumber: int32(le.Uint32(p[16:])),
			PlatformID:  int32(le.Uint32(p[20:])),
			Flags:       kmsd.HostBuildFlag(le.Uint32(p[24:])),
		})
	}
	return db, nil
}

// table returns the bytes of a list of count entries of size bytes at off.
// vlmcsd checks only that off is inside the file. This checks that the
// whole list is.
func table(b []byte, off uint64, count, size int) ([]byte, error) {
	if count == 0 {
		return nil, nil
	}
	end := off + uint64(count)*uint64(size)
	if off > uint64(len(b)) || end > uint64(len(b)) || end < off {
		return nil, fmt.Errorf("reading %d entries at offset %d of %d bytes: %w", count, off, len(b), ErrFormat)
	}
	return b[off:end], nil
}

// cstring returns the string that ends in a zero at off. The file ends in a
// zero, so every string inside it ends.
func cstring(b []byte, off uint64) (string, error) {
	if off >= uint64(len(b)) {
		return "", fmt.Errorf("reading a string at offset %d of %d bytes: %w", off, len(b), ErrFormat)
	}
	s := b[off:]
	return string(s[:bytes.IndexByte(s, 0)]), nil
}
