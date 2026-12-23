package kmd

import (
	"bytes"
	_ "embed"
	"errors"
	"flag"
	"os"
	"reflect"
	"testing"

	"github.com/kenshaw/kmsd"
)

var update = flag.Bool("update", false, "write kmsd.kmd from vlmcsd.kmd and the new entries")

// upstreamData is etc/vlmcsd.kmd of vlmcsd at the reference commit.
//
//go:embed vlmcsd.kmd
var upstreamData []byte

// The indexes in the database of vlmcsd that the new entries use.
const (
	// appOffice is the application Office2013+.
	appOffice = 2
	// csvlkOffice2019 is the CSVLK of Office 2019. D24 says why the new
	// products use it.
	csvlkOffice2019 = 5
)

// newProduct is a KMS ID or a SKU that kmsd adds to the database of vlmcsd.
type newProduct struct {
	guid string
	name string
	// kms is the name of the KMS item of a SKU, and empty for a KMS item.
	kms string
}

// newProducts are the entries that D24 adds, in their order in kmsd.kmd. The
// IDs come from the license files of Office LTSC 2024 of version 16.0.17932,
// as D24 says. A KMS ID is in the policy vl:policy and a SKU ID is
// productSkuId of the file <product>VL_KMS_Client_AE-ul.xrm-ms. The names
// follow the names of the Office 2019 entries of vlmcsd.
var newProducts = []newProduct{
	{"86d50b16-4808-41af-b83b-b338274318b2", "Office 2021", ""},
	{"a8973cb5-bf03-0a4c-9cef-703099645ab3", "Office 2024", ""},

	{"1fe429d8-3fa7-4a39-b6f0-03dded42fe14", "Office Access 2021", "Office 2021"},
	{"ea71effc-69f1-4925-9991-2f5e319bbc24", "Office Excel 2021", "Office 2021"},
	{"a5799e4c-f83c-4c6e-9516-dfe9b696150b", "Office Outlook 2021", "Office 2021"},
	{"6e166cc3-495d-438a-89e7-d7c9e6fd4dea", "Office Powerpoint 2021", "Office 2021"},
	{"fbdb3e18-a8ef-4fb3-9183-dffd60bd0984", "Office Professional Plus 2021", "Office 2021"},
	{"76881159-155c-43e0-9db7-2d70a9a3a4ca", "Office Project Pro 2021", "Office 2021"},
	{"6dd72704-f752-4b71-94c7-11cec6bfc355", "Office Project Standard 2021", "Office 2021"},
	{"aa66521f-2370-4ad8-a2bb-c095e3e4338f", "Office Publisher 2021", "Office 2021"},
	{"1f32a9af-1274-48bd-ba1e-1ab7508a23e8", "Office Skype for Business 2021", "Office 2021"},
	{"080a45c5-9f9f-49eb-b4b0-c3c610a5ebd3", "Office Standard 2021", "Office 2021"},
	{"fb61ac9a-1688-45d2-8f6b-0674dbffa33c", "Office Visio Pro 2021", "Office 2021"},
	{"72fce797-1884-48dd-a860-b2f6a5efd3ca", "Office Visio Standard 2021", "Office 2021"},
	{"abe28aea-625a-43b1-8e30-225eb8fbd9e5", "Office Word 2021", "Office 2021"},

	// The previews of Office 2024 use the KMS ID of Office 2021. vlmcsd puts
	// the previews of Office 2019 under Office 2016 in the same way.
	{"fceda083-1203-402a-8ec4-3d7ed9f3648c", "Office Professional Plus 2024 Preview", "Office 2021"},
	{"aaea0dc8-78e1-4343-9f25-b69b83dd1bce", "Office Project Pro 2024 Preview", "Office 2021"},
	{"4ab4d849-aabc-43fb-87ee-3aed02518891", "Office Visio Pro 2024 Preview", "Office 2021"},

	{"72e9faa7-ead1-4f3d-9f6e-3abc090a81d7", "Office Access 2024", "Office 2024"},
	{"cbbba2c3-0ff5-4558-846a-043ef9d78559", "Office Excel 2024", "Office 2024"},
	{"bef3152a-8a04-40f2-a065-340c3f23516d", "Office Outlook 2024", "Office 2024"},
	{"b63626a4-5f05-4ced-9639-31ba730a127e", "Office Powerpoint 2024", "Office 2024"},
	{"8d368fc1-9470-4be2-8d66-90e836cbb051", "Office Professional Plus 2024", "Office 2024"},
	{"f510af75-8ab7-4426-a236-1bfb95c34ff8", "Office Project Pro 2024", "Office 2024"},
	{"9f144f27-2ac5-40b9-899d-898c2b8b4f81", "Office Project Standard 2024", "Office 2024"},
	{"0002290a-2091-4324-9e53-3cfe28884cde", "Office Skype for Business 2024", "Office 2024"},
	{"bbac904f-6a7e-418a-bb4b-24c85da06187", "Office Standard 2024", "Office 2024"},
	{"fa187091-8246-47b1-964f-80a0b1e5d69a", "Office Visio Pro 2024", "Office 2024"},
	{"923fa470-aa71-4b8b-b35c-36b79bf9f44b", "Office Visio Standard 2024", "Office 2024"},
	{"d0eded01-0881-4b37-9738-190400095098", "Office Word 2024", "Office 2024"},
}

// buildKmsd returns kmsd.kmd: the database of vlmcsd with the new entries at
// the end of its lists (D24).
func buildKmsd(t *testing.T) []byte {
	t.Helper()
	db, err := Parse(upstreamData)
	if err != nil {
		t.Fatal(err)
	}
	kms := map[string]uint8{}
	for _, p := range newProducts {
		g, err := kmsd.ParseGUID(p.guid)
		if err != nil {
			t.Fatal(err)
		}
		if db.Name(g) != "" {
			t.Fatalf("the database of vlmcsd already holds %s as %q", p.guid, db.Name(g))
		}
		item := kmsd.Product{
			GUID:            g,
			Name:            p.name,
			AppIndex:        appOffice,
			ProtocolVersion: 6,
			NCountPolicy:    5,
			EPIDIndex:       csvlkOffice2019,
		}
		if p.kms == "" {
			item.KMSIndex = uint8(len(db.KMSItems))
			kms[p.name] = item.KMSIndex
			db.KMSItems = append(db.KMSItems, item)
			continue
		}
		index, ok := kms[p.kms]
		if !ok {
			t.Fatalf("SKU %s names the KMS item %q, which comes after it or is not there", p.name, p.kms)
		}
		item.KMSIndex = index
		db.SKUs = append(db.SKUs, item)
	}
	b, err := Encode(db)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestTheEmbeddedDatabaseIsCurrent builds kmsd.kmd from vlmcsd.kmd and the
// new entries, and compares it with the embedded file. With -update it
// writes the file instead.
func TestTheEmbeddedDatabaseIsCurrent(t *testing.T) {
	t.Parallel()
	b := buildKmsd(t)
	if *update {
		if err := os.WriteFile("kmsd.kmd", b, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	if !bytes.Equal(b, defaultData) {
		t.Fatal("kmsd.kmd is not current. Run go test -run TestTheEmbeddedDatabaseIsCurrent -update ./kmd")
	}
}

// TestEncodeWritesTheFileOfVlmcsd encodes the parsed database of vlmcsd and
// expects the bytes of etc/vlmcsd.kmd.
func TestEncodeWritesTheFileOfVlmcsd(t *testing.T) {
	t.Parallel()
	db, err := Parse(upstreamData)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Encode(db)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(b, upstreamData) {
		t.Fatalf("got %d bytes that differ from the %d bytes of vlmcsd.kmd", len(b), len(upstreamData))
	}
	again, err := Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(again, db) {
		t.Fatal("the database changed in a round trip")
	}
}

// TestEncodeRefuses gives Encode each database that the format cannot hold.
func TestEncodeRefuses(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name  string
		spoil func(db *kmsd.Database)
	}{
		{"no CSVLK", func(db *kmsd.Database) { db.CSVLKs = nil }},
		{"too many CSVLKs", func(db *kmsd.Database) { db.CSVLKs = make([]kmsd.CSVLK, 256) }},
		{"KMS index", func(db *kmsd.Database) { db.SKUs[0].KMSIndex = 200 }},
		{"CSVLK index", func(db *kmsd.Database) { db.KMSItems[0].EPIDIndex = 200 }},
		{"zero in a name", func(db *kmsd.Database) { db.SKUs[0].Name = "a\x00b" }},
	} {
		db := Default()
		c.spoil(db)
		if _, err := Encode(db); !errors.Is(err, ErrDatabase) {
			t.Errorf("%s: got %v, and want ErrDatabase", c.name, err)
		}
	}
}
