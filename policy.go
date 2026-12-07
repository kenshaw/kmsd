package kmsd

import (
	"encoding/binary"
	"fmt"
	"io"
	"time"
)

// The defaults of the policy, from shared_globals.c.
const (
	// DefaultActivationInterval is 2 hours in minutes.
	DefaultActivationInterval = 60 * 2
	// DefaultRenewalInterval is 7 days in minutes.
	DefaultRenewalInterval = 60 * 24 * 7
)

// The limits of the policy, from kms.c.
const (
	// maxRequiredClients is the largest count of clients that a request can
	// ask for twice over. kms.c refuses more than 1000 minimum clients.
	maxRequiredClients = 2000
	// maxClockSkew is the largest difference in seconds between the time of
	// the client and the time of the server, when the server checks it.
	maxClockSkew = 60 * 60 * 4
)

// Policy answers KMS requests from a product database. It holds the settings
// of vlmcsd that change a response. It is CreateResponseBaseCallback in
// kms.c and the globals that it reads. A Policy holds no state that changes
// after Start, so more than one goroutine can use it.
type Policy struct {
	// DB is the product database. It must hold at least one CSVLK.
	DB *Database
	// EPIDs holds the ePID of each CSVLK by its index. An empty string means
	// the default of the database, or a random ePID at randomization level
	// 2. This is the Epid of KmsResponseParameters.
	EPIDs []string
	// HWIDs holds the HWID of each CSVLK by its index, for a CSVLK whose
	// ePID is set. nil means the default HWID.
	HWIDs []*[8]byte
	// RandomizationLevel is 0 for the ePIDs of the database, 1 for random
	// ePIDs made once at Start, and 2 for a random ePID in each response.
	RandomizationLevel int
	// LCID is the language of a random ePID. 0 means a random language.
	LCID uint16
	// HostBuild is the build of Windows that a random ePID names. 0 means a
	// random build.
	HostBuild uint16
	// NDR64 tells whether the RPC layer of the server accepts NDR64. A
	// random host build agrees with it. Start sets it from the build that
	// it picks when NDR64Set is false, as randomPidInit does.
	NDR64 bool
	// NDR64Set is true when the configuration set NDR64.
	NDR64Set bool
	// Whitelisting is the white listing level, from 0 to 3. Bit 1 refuses a
	// product that the database does not hold, or whose application does not
	// match. Bit 2 refuses a retail or preview product.
	Whitelisting uint32
	// CheckClientTime refuses a client whose time differs from the time of
	// the server by more than 4 hours.
	CheckClientTime bool
	// ActivationInterval and RenewalInterval are the intervals in minutes
	// that a response tells the client.
	ActivationInterval uint32
	RenewalInterval    uint32
	// Now is the clock. nil means time.Now (D14).
	Now func() time.Time
	// Rand is the source of randomness. nil means crypto/rand (D14).
	Rand io.Reader
	// Observe, when set, is called once for each base request that Base
	// answers or refuses, for the logs and the metrics (D11).
	Observe func(Event)
}

// Event is one request that the policy answered or refused.
type Event struct {
	// Request is the base request.
	Request *Request
	// Response is the base response, or nil when Err is set.
	Response *Response
	// Err is the refusal, an HRESULT, or nil.
	Err error
	// IP is the address of the client.
	IP string
}

// NewPolicy returns a policy for db with the defaults of vlmcsd: random
// ePIDs made at start, NDR64 on, and the default intervals. The caller
// changes the fields, then calls Start.
func NewPolicy(db *Database) *Policy {
	return &Policy{
		DB:                 db,
		RandomizationLevel: 1,
		NDR64:              true,
		ActivationInterval: DefaultActivationInterval,
		RenewalInterval:    DefaultRenewalInterval,
	}
}

// Start makes the policy ready to answer. At randomization level 1 it makes
// a random ePID for each CSVLK whose ePID is not set, as randomPidInit does.
func (p *Policy) Start() error {
	if p.DB == nil || len(p.DB.CSVLKs) == 0 {
		return ErrDatabase
	}
	if len(p.EPIDs) < len(p.DB.CSVLKs) {
		p.EPIDs = append(p.EPIDs, make([]string, len(p.DB.CSVLKs)-len(p.EPIDs))...)
	}
	if len(p.HWIDs) < len(p.DB.CSVLKs) {
		p.HWIDs = append(p.HWIDs, make([]*[8]byte, len(p.DB.CSVLKs)-len(p.HWIDs))...)
	}
	for i, e := range p.EPIDs {
		if e != "" {
			if err := (&Response{}).SetEPID(e); err != nil {
				return fmt.Errorf("checking the ePID of CSVLK %d: %w", i, err)
			}
		}
	}
	if p.RandomizationLevel != 1 {
		return nil
	}
	lang := p.LCID
	if lang == 0 {
		n, err := p.randInt()
		if err != nil {
			return err
		}
		lang = lcids[n%uint32(len(lcids))]
	}
	for i := range p.DB.CSVLKs {
		if p.EPIDs[i] != "" {
			continue
		}
		if p.HostBuild == 0 && len(p.DB.HostBuilds) > 0 {
			var index int
			var err error
			if p.NDR64Set {
				index, err = p.randomServerType()
			} else {
				var n uint32
				n, err = p.randInt()
				index = int(n % uint32(len(p.DB.HostBuilds)))
				p.NDR64 = p.DB.HostBuilds[index].Flags&UseNDR64 != 0
			}
			if err != nil {
				return err
			}
			p.HostBuild = uint16(p.DB.HostBuilds[index].BuildNumber)
		}
		epid, err := p.randomEPID(i, int16(lang), int32(p.HostBuild))
		if err != nil {
			return err
		}
		p.EPIDs[i] = epid
	}
	return nil
}

// Respond answers one KMS request of any version, as the RPC layer hands it
// over: the request bytes from the version on. It returns the response, or
// an error. An HRESULT error is the code that the server sends to the
// client. ip is the address of the client, for the log.
func (p *Policy) Respond(req []byte, ip string) ([]byte, error) {
	if len(req) < versionSize {
		return nil, ErrInvalidData
	}
	switch binary.LittleEndian.Uint16(req[2:]) {
	case 4:
		if len(req) < RequestV4Size {
			return nil, ErrInvalidData
		}
		return p.responseV4(req, ip)
	case 5, 6:
		if len(req) < RequestV6Size {
			return nil, ErrInvalidData
		}
		return p.responseV6(req, ip)
	}
	return nil, ErrInvalidData
}

// Base makes the base response to a base request. It is
// CreateResponseBaseCallback in kms.c. hwid is nil for V4 and V5. For V6 it
// holds the default HWID, and Base replaces it when the configuration sets
// one for the CSVLK of the product.
func (p *Policy) Base(req *Request, hwid *[8]byte, ip string) (*Response, error) {
	resp, err := p.base(req, hwid)
	if p.Observe != nil {
		p.Observe(Event{Request: req, Response: resp, Err: err, IP: ip})
	}
	return resp, err
}

// base is Base without the call of Observe.
func (p *Policy) base(req *Request, hwid *[8]byte) (*Response, error) {
	if p.DB == nil || len(p.DB.CSVLKs) == 0 {
		return nil, ErrDatabase
	}
	required := uint32(1)
	if req.NPolicy >= 1 {
		// The shift wraps as the DWORD of the C code does.
		required = req.NPolicy << 1
	}
	index := p.DB.kmsIndex(req.KMSID)
	if required > maxRequiredClients {
		return nil, ErrInvalidData
	}
	if p.CheckClientTime {
		skew := UnixTime(req.ClientTime) - p.now().Unix()
		if skew > maxClockSkew || skew < -maxClockSkew {
			return nil, ErrTimestamp
		}
	}
	if p.Whitelisting&2 != 0 && index >= 0 && (p.DB.KMSItems[index].IsPreview || p.DB.KMSItems[index].IsRetail) {
		return nil, ErrProduct
	}
	if p.Whitelisting&1 != 0 && index < 0 {
		return nil, ErrProduct
	}
	epidIndex := 0
	if index >= 0 {
		epidIndex = int(p.DB.KMSItems[index].EPIDIndex)
	}
	if p.Whitelisting&1 != 0 && index >= 0 {
		app := int(p.DB.KMSItems[index].AppIndex)
		if app >= len(p.DB.Apps) || p.DB.Apps[app].GUID != req.AppID {
			return nil, ErrProduct
		}
	}

	resp := &Response{
		MinorVer:           req.MinorVer,
		MajorVer:           req.MajorVer,
		CMID:               req.CMID,
		ClientTime:         req.ClientTime,
		Count:              max(required, uint32(p.DB.CSVLKs[epidIndex].MinActiveClients)),
		ActivationInterval: p.ActivationInterval,
		RenewalInterval:    p.RenewalInterval,
	}
	epid, err := p.epid(epidIndex, hwid)
	if err != nil {
		return nil, err
	}
	if err := resp.SetEPID(epid); err != nil {
		return nil, err
	}
	return resp, nil
}

// epid is getEpid in kms.c.
func (p *Policy) epid(index int, hwid *[8]byte) (string, error) {
	if index < len(p.EPIDs) && p.EPIDs[index] != "" {
		if hwid != nil && index < len(p.HWIDs) && p.HWIDs[index] != nil {
			*hwid = *p.HWIDs[index]
		}
		return p.EPIDs[index], nil
	}
	if p.RandomizationLevel == 2 {
		return p.randomEPID(index, int16(p.LCID), int32(p.HostBuild))
	}
	return p.DB.CSVLKs[index].EPID, nil
}

// random16 is get16RandomBytes.
func (p *Policy) random16(b []byte) error {
	if _, err := io.ReadFull(p.random(), b); err != nil {
		return fmt.Errorf("reading random bytes: %w", err)
	}
	return nil
}

// rand returns a random number of 32 bits, rand32 in types.h.
func (p *Policy) rand() (uint32, error) {
	var b [4]byte
	if err := p.random16(b[:]); err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint32(b[:]), nil
}

// randInt returns a random number of 31 bits, where the C code calls rand.
// With glibc, rand32 is (rand() << 1) | (rand() & 1), so the top 31 bits of a
// rand32 are one rand. A source that repeats what the C oracle wrote then
// gives the same numbers as the C code (D21).
func (p *Policy) randInt() (uint32, error) {
	n, err := p.rand()
	return n >> 1, err
}

func (p *Policy) now() time.Time {
	if p.Now != nil {
		return p.Now()
	}
	return defaultNow()
}

func (p *Policy) random() io.Reader {
	if p.Rand != nil {
		return p.Rand
	}
	return defaultRand
}
