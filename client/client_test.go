package client_test

import (
	"errors"
	"testing"
	"time"

	"github.com/kenshaw/kmsd"
	"github.com/kenshaw/kmsd/client"
	"github.com/kenshaw/kmsd/internal/oracle"
	"github.com/kenshaw/kmsd/kmd"
)

func TestFindSKU(t *testing.T) {
	t.Parallel()
	db := kmd.Default()
	if i, err := client.FindSKU(db, "1"); err != nil || i != 0 {
		t.Errorf("by number: got %d and %v", i, err)
	}
	name := db.SKUs[10].Name
	if i, err := client.FindSKU(db, name); err != nil || db.SKUs[i].Name != name {
		t.Errorf("by name %q: got %d and %v", name, i, err)
	}
	for _, bad := range []string{"0", "100000", "no such product"} {
		if _, err := client.FindSKU(db, bad); !errors.Is(err, client.ErrProduct) {
			t.Errorf("FindSKU(%q): got %v, and want ErrProduct", bad, err)
		}
	}
}

// TestNewRequest checks the fields that CreateRequestBase in vlmcs.c sets.
func TestNewRequest(t *testing.T) {
	t.Parallel()
	db := kmd.Default()
	now := time.Unix(1767225600, 0)
	c := &client.Client{Now: func() time.Time { return now }, Rand: oracle.Rand(0x22)}
	r, err := c.NewRequest(db, 0)
	if err != nil {
		t.Fatal(err)
	}
	sku := db.SKUs[0]
	if r.ActID != sku.GUID || r.KMSID != db.KMSItems[sku.KMSIndex].GUID || r.AppID != db.Apps[sku.AppIndex].GUID ||
		r.MajorVer != uint16(sku.ProtocolVersion) || r.NPolicy != uint32(sku.NCountPolicy) ||
		r.ClientTime != kmsd.FileTime(now) || r.LicenseStatus != 2 || r.BindingExpiration != 43200 {
		t.Errorf("the request is %+v", r)
	}
	if r.CMID[7]>>4 != 4 || r.CMID[8]>>6 != 2 {
		t.Errorf("the CMID %v is not a random UUID of version 4", r.CMID)
	}
	if r.Workstation() == "" {
		t.Error("the workstation name is empty")
	}
	if _, err := c.NewRequest(db, len(db.SKUs)); !errors.Is(err, client.ErrProduct) {
		t.Errorf("a product past the end: got %v, and want ErrProduct", err)
	}
}
