package kmsd

import (
	"fmt"
	"slices"
	"time"
)

// lcids are the language IDs that a random ePID can hold, LcidList in kms.c,
// copied as D18 permits.
var lcids = [...]uint16{
	1078, 1052, 1025, 2049, 3073, 4097, 5121, 6145, 7169, 8193, 9217, 10241,
	11265, 12289, 13313, 14337, 15361, 16385, 1067, 1068, 2092, 1069, 1059, 1093,
	5146, 1026, 1027, 1028, 2052, 3076, 4100, 5124, 1050, 4122, 1029, 1030,
	1125, 1043, 2067, 1033, 2057, 3081, 4105, 5129, 6153, 7177, 8201, 9225,
	10249, 11273, 12297, 13321, 1061, 1080, 1065, 1035, 1036, 2060, 3084, 4108,
	5132, 6156, 1079, 1110, 1031, 2055, 3079, 4103, 5127, 1032, 1095, 1037,
	1081, 1038, 1039, 1057, 1040, 2064, 1041, 1099, 1087, 1111, 1042, 1088,
	1062, 1063, 1071, 1086, 2110, 1100, 1082, 1153, 1102, 1104, 1044, 2068,
	1045, 1046, 2070, 1094, 1131, 2155, 3179, 1048, 1049, 9275, 4155, 5179,
	3131, 1083, 2107, 8251, 6203, 7227, 1103, 2074, 6170, 3098, 7194, 1051,
	1060, 1034, 2058, 3082, 4106, 5130, 6154, 7178, 8202, 9226, 10250, 11274,
	12298, 13322, 14346, 15370, 16394, 17418, 18442, 19466, 20490, 1089, 1053, 2077,
	1114, 1097, 1092, 1098, 1054, 1074, 1058, 1056, 1091, 2115, 1066, 1106,
	1076, 1077,
}

// buildTime is BUILD_TIME in kms.c. A random ePID never holds a date later
// than the clock, and the clock counts as no earlier than this.
const buildTime = 1538922811

// randomEPID is generateRandomPid in kms.c. index is the index of the
// CSVLK. A lang below 1 means a random language, and a hostBuild of 0 means a
// random build.
func (p *Policy) randomEPID(index int, lang int16, hostBuild int32) (string, error) {
	db := p.DB
	if len(db.HostBuilds) == 0 {
		return "", fmt.Errorf("making a random ePID: %w", ErrNoHostBuild)
	}
	if hostBuild == 0 {
		i, err := p.randomServerType()
		if err != nil {
			return "", err
		}
		hostBuild = db.HostBuilds[i].BuildNumber
	}
	csvlk := db.CSVLKs[index]
	n, err := p.rand()
	if err != nil {
		return "", err
	}
	keyID := csvlk.MinKeyID
	if span := csvlk.MaxKeyID - csvlk.MinKeyID; span != 0 {
		keyID += n % span
	}
	if lang < 1 {
		if n, err = p.randInt(); err != nil {
			return "", err
		}
		lang = int16(lcids[n%uint32(len(lcids))])
	}
	minTime := max(csvlk.ReleaseDate, p.releaseDate(hostBuild))
	maxTime := max(p.now().Unix(), buildTime)
	if n, err = p.rand(); err != nil {
		return "", err
	}
	kmsTime := minTime
	span := maxTime - minTime
	if span < 0 {
		span = -span
	}
	if span != 0 {
		kmsTime += int64(n) % span
	}
	t := time.Unix(kmsTime, 0).UTC()
	return fmt.Sprintf("%05d-%05d-%03d-%06d-03-%d-%d.0000-%03d%04d",
		p.platformID(hostBuild), csvlk.GroupID, keyID/1000000, keyID%1000000,
		lang, hostBuild, t.YearDay(), t.Year()), nil
}

// randomServerType is getRandomServerType in kms.c: a random host build
// whose support of NDR64 agrees with the server. The C code tries until one
// agrees, and loops for ever when none does. This picks from the builds that
// agree, or from all of them when none does.
func (p *Policy) randomServerType() (int, error) {
	var agree []int
	for i, b := range p.DB.HostBuilds {
		if (b.Flags&UseNDR64 != 0) == p.NDR64 {
			agree = append(agree, i)
		}
	}
	n, err := p.randInt()
	if err != nil {
		return 0, err
	}
	if len(agree) == 0 {
		return int(n % uint32(len(p.DB.HostBuilds))), nil
	}
	return agree[n%uint32(len(agree))], nil
}

// platformID is getPlatformId in kms.c.
func (p *Policy) platformID(hostBuild int32) int32 {
	for _, b := range p.DB.HostBuilds {
		if b.BuildNumber <= hostBuild {
			return b.PlatformID
		}
	}
	return p.DB.HostBuilds[len(p.DB.HostBuilds)-1].PlatformID
}

// releaseDate is getReleaseDate in kms.c.
func (p *Policy) releaseDate(hostBuild int32) int64 {
	for _, b := range slices.Backward(p.DB.HostBuilds) {
		if b.BuildNumber >= hostBuild {
			return b.ReleaseDate
		}
	}
	return p.DB.HostBuilds[0].ReleaseDate
}
