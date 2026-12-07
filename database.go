package kmsd

import "slices"

// Database is a product database: the applications, the KMS IDs, the SKUs,
// the CSVLKs and the host builds. The kmd package reads one from the format
// of vlmcsd.kmd. This is VlmcsdHeader_t in kms.h, with its lists.
type Database struct {
	// MajorVer and MinorVer are the version of the format.
	MajorVer, MinorVer uint16
	// Flags are the flags of the header.
	Flags uint8
	// CSVLKs are the keys of a real KMS host, one for each ePID index.
	CSVLKs []CSVLK
	// Apps are the applications, such as Windows and Office.
	Apps []Product
	// KMSItems are the KMS IDs that a server counts and activates.
	KMSItems []Product
	// SKUs are the products that a client activates.
	SKUs []Product
	// HostBuilds are the Windows builds that a KMS host can run.
	HostBuilds []HostBuild
}

// CSVLK is CsvlkData_t in kms.h.
type CSVLK struct {
	// EPID is the default ePID.
	EPID string
	// IniName is the name of the CSVLK in the INI file, such as Windows.
	IniName string
	// Name is the full name, which can be empty.
	Name string
	// ReleaseDate is the time of the release, in seconds since 1970.
	ReleaseDate int64
	// GroupID is the group of the key, the second part of an ePID.
	GroupID uint32
	// MinKeyID and MaxKeyID bound the key ID of a random ePID.
	MinKeyID, MaxKeyID uint32
	// MinActiveClients is the least count of clients that a response holds.
	MinActiveClients uint8
}

// Product is an application, a KMS ID or a SKU. This is VlmcsdData_t in
// kms.h.
type Product struct {
	GUID            GUID
	Name            string
	AppIndex        uint8
	KMSIndex        uint8
	ProtocolVersion uint8
	NCountPolicy    uint8
	IsRetail        bool
	IsPreview       bool
	EPIDIndex       uint8
}

// HostBuildFlag is a flag of a host build, HostBuildFlag in kms.h.
type HostBuildFlag uint32

// The flags of a host build.
const (
	// UseNDR64 marks a build whose RPC accepts NDR64.
	UseNDR64 HostBuildFlag = 1 << 0
	// UseForEPID marks a build that a random ePID can name.
	UseForEPID HostBuildFlag = 1 << 1
	// MayBeServer marks a build of a server edition.
	MayBeServer HostBuildFlag = 1 << 2
)

// HostBuild is HostBuild_t in kms.h.
type HostBuild struct {
	DisplayName string
	// ReleaseDate is the time of the release, in seconds since 1970.
	ReleaseDate int64
	BuildNumber int32
	PlatformID  int32
	Flags       HostBuildFlag
}

// Name returns the name of the product with the GUID g, from the
// applications, the KMS IDs and the SKUs, in the way that logRequest in
// kms.c looks it up. It returns "" when no list holds g.
func (db *Database) Name(g GUID) string {
	for _, list := range slices.Backward([][]Product{db.Apps, db.KMSItems, db.SKUs}) {
		for _, item := range slices.Backward(list) {
			if item.GUID == g {
				return item.Name
			}
		}
	}
	return ""
}

// kmsIndex returns the index of the KMS ID g in db.KMSItems, or -1. It
// searches from the end, as getProductIndex in kms.c does.
func (db *Database) kmsIndex(g GUID) int {
	for i, item := range slices.Backward(db.KMSItems) {
		if item.GUID == g {
			return i
		}
	}
	return -1
}
