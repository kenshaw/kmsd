package kmd

import (
	"encoding/binary"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/kenshaw/kmsd"
)

// ErrDatabase is the error for a database that the format of version 2
// cannot hold.
const ErrDatabase Error = "the database does not fit the format of version 2"

// Encode writes db in the format that Parse reads, which is VlmcsdHeader_t
// in kms.h. It writes the major version 2, whatever db holds.
//
// It writes the parts in the order of etc/vlmcsd.kmd of vlmcsd: the header
// with the CSVLKs, the applications, the KMS items, the SKUs and the host
// builds, then the strings. The strings are the ePID, the INI name and the
// full name of each CSVLK, the name of each host build, and then the name of
// each application, KMS item and SKU. Each string ends in a zero, so the file
// ends in a zero. Encode of the result of Parse of that file gives the same
// bytes.
func Encode(db *kmsd.Database) ([]byte, error) {
	if len(db.CSVLKs) == 0 || len(db.CSVLKs) > math.MaxUint8 {
		return nil, fmt.Errorf("writing %d CSVLKs: %w", len(db.CSVLKs), ErrDatabase)
	}
	lists := [][]kmsd.Product{db.Apps, db.KMSItems, db.SKUs}
	for l, list := range lists {
		for i, item := range list {
			if (len(db.Apps) != 0 && int(item.AppIndex) >= len(db.Apps)) || int(item.KMSIndex) >= len(db.KMSItems) || int(item.EPIDIndex) >= len(db.CSVLKs) {
				return nil, fmt.Errorf("writing product %d of list %d, whose index is outside its list: %w", i, l, ErrDatabase)
			}
		}
	}

	le := binary.LittleEndian
	tables := headerSize + len(db.CSVLKs)*csvlkSize
	offsets := make([]int, 4)
	for l, list := range lists {
		offsets[l] = tables
		tables += len(list) * itemSize
	}
	offsets[3] = tables
	tables += len(db.HostBuilds) * hostBuildSize
	if tables > math.MaxInt32 {
		return nil, fmt.Errorf("writing tables of %d bytes: %w", tables, ErrDatabase)
	}

	b := make([]byte, tables)
	var strs []byte
	var err error
	// str adds s and its zero to the strings after the tables, and returns
	// the offset of s in the file.
	str := func(s string) uint64 {
		if strings.IndexByte(s, 0) >= 0 && err == nil {
			err = fmt.Errorf("writing the string %q, which holds a zero: %w", s, ErrDatabase)
		}
		off := uint64(tables + len(strs))
		strs = append(append(strs, s...), 0)
		return off
	}

	copy(b, magic)
	le.PutUint16(b[4:], db.MinorVer)
	le.PutUint16(b[6:], majorVersion)
	b[8] = uint8(len(db.CSVLKs))
	b[9] = db.Flags
	for l, list := range lists {
		le.PutUint32(b[12+4*l:], uint32(len(list)))
		le.PutUint64(b[32+8*l:], uint64(offsets[l]))
	}
	le.PutUint32(b[24:], uint32(len(db.HostBuilds)))
	le.PutUint64(b[56:], uint64(offsets[3]))

	for i, c := range db.CSVLKs {
		p := headerSize + i*csvlkSize
		// getNextString in kms.c finds the INI name and the full name after
		// the ePID, so the three strings stay together.
		le.PutUint64(b[p:], str(c.EPID))
		str(c.IniName)
		str(c.Name)
		le.PutUint64(b[p+8:], uint64(c.ReleaseDate))
		le.PutUint32(b[p+16:], c.GroupID)
		le.PutUint32(b[p+20:], c.MinKeyID)
		le.PutUint32(b[p+24:], c.MaxKeyID)
		b[p+28] = c.MinActiveClients
	}
	for i, h := range db.HostBuilds {
		p := offsets[3] + i*hostBuildSize
		le.PutUint64(b[p:], str(h.DisplayName))
		le.PutUint64(b[p+8:], uint64(h.ReleaseDate))
		le.PutUint32(b[p+16:], uint32(h.BuildNumber))
		le.PutUint32(b[p+20:], uint32(h.PlatformID))
		le.PutUint32(b[p+24:], uint32(h.Flags))
	}
	for l, list := range lists {
		for i, item := range list {
			p := offsets[l] + i*itemSize
			copy(b[p:], item.GUID[:])
			le.PutUint64(b[p+16:], str(item.Name))
			b[p+24] = item.AppIndex
			b[p+25] = item.KMSIndex
			b[p+26] = item.ProtocolVersion
			b[p+27] = item.NCountPolicy
			b[p+28] = boolByte(item.IsRetail)
			b[p+29] = boolByte(item.IsPreview)
			b[p+30] = item.EPIDIndex
		}
	}
	if err != nil {
		return nil, err
	}
	return slices.Concat(b, strs), nil
}

// boolByte returns 1 for true and 0 for false, as the uint8 flags of
// VlmcsdData_t hold them.
func boolByte(v bool) byte {
	if v {
		return 1
	}
	return 0
}
