package client

import (
	"encoding/binary"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/kenshaw/kmsd"
)

// The defaults of a request, from vlmcs.c.
const (
	// DefaultLicenseStatus is 2, the grace time out of the box.
	DefaultLicenseStatus = 2
	// DefaultBindingExpiration is 30 days in minutes.
	DefaultBindingExpiration = 43200
)

// The parts of a random workstation name, ClientDnsNames in vlmcs.c, copied
// as D18 permits.
var (
	dnsFirst  = [...]string{"www", "ftp", "kms", "hack-me", "smtp", "ns1", "mx1", "ns1", "pop3", "imap", "mail", "dns", "headquarter", "we-love", "_vlmcs._tcp", "ceo-laptop"}
	dnsSecond = [...]string{".microsoft", ".apple", ".amazon", ".samsung", ".adobe", ".google", ".yahoo", ".facebook", ".ubuntu", ".oracle", ".borland", ".htc", ".acer", ".windows", ".linux", ".sony"}
	dnsTLD    = [...]string{".com", ".net", ".org", ".cn", ".co.uk", ".de", ".com.tw", ".us", ".fr", ".it", ".me", ".info", ".biz", ".co.jp", ".ua", ".at", ".es", ".pro", ".by", ".ru", ".pl", ".kr"}
)

// FindSKU returns the index of a SKU in db by its number, counted from 1, or
// by its name in any case, as the -l of vlmcs reads it.
func FindSKU(db *kmsd.Database, s string) (int, error) {
	if n, err := strconv.Atoi(s); err == nil {
		if n < 1 || n > len(db.SKUs) {
			return 0, fmt.Errorf("finding the product %d of %d: %w", n, len(db.SKUs), ErrProduct)
		}
		return n - 1, nil
	}
	for i, p := range slices.Backward(db.SKUs) {
		if strings.EqualFold(p.Name, s) {
			return i, nil
		}
	}
	return 0, fmt.Errorf("finding the product %q: %w", s, ErrProduct)
}

// NewRequest returns a base request for the SKU at index sku of db, as
// CreateRequestBase in vlmcs.c builds it: the version, the IDs and the count
// policy of the product, the time of the clock, a random CMID of version 4
// and a random workstation name. The caller can change any field after.
func (c *Client) NewRequest(db *kmsd.Database, sku int) (*kmsd.Request, error) {
	if sku < 0 || sku >= len(db.SKUs) {
		return nil, fmt.Errorf("making a request for product %d: %w", sku, ErrProduct)
	}
	p := db.SKUs[sku]
	if int(p.AppIndex) >= len(db.Apps) || int(p.KMSIndex) >= len(db.KMSItems) {
		return nil, fmt.Errorf("making a request for product %d, whose lists are short: %w", sku, ErrProduct)
	}
	r := &kmsd.Request{
		MajorVer:          uint16(p.ProtocolVersion),
		LicenseStatus:     DefaultLicenseStatus,
		BindingExpiration: DefaultBindingExpiration,
		AppID:             db.Apps[p.AppIndex].GUID,
		KMSID:             db.KMSItems[p.KMSIndex].GUID,
		ActID:             p.GUID,
		NPolicy:           uint32(p.NCountPolicy),
		ClientTime:        kmsd.FileTime(c.now()),
	}
	if _, err := io.ReadFull(c.random(), r.CMID[:]); err != nil {
		return nil, fmt.Errorf("reading a random CMID: %w", err)
	}
	// The reserved bits and the version 4 of a random UUID.
	r.CMID[8] = r.CMID[8]&0x3f | 0x80
	binary.LittleEndian.PutUint16(r.CMID[6:], binary.LittleEndian.Uint16(r.CMID[6:])&0x0fff|0x4000)
	var b [12]byte
	if _, err := io.ReadFull(c.random(), b[:]); err != nil {
		return nil, fmt.Errorf("reading a random workstation name: %w", err)
	}
	le := binary.LittleEndian
	r.SetWorkstation(dnsFirst[le.Uint32(b[0:])%uint32(len(dnsFirst))] +
		dnsSecond[le.Uint32(b[4:])%uint32(len(dnsSecond))] +
		dnsTLD[le.Uint32(b[8:])%uint32(len(dnsTLD))])
	return r, nil
}
