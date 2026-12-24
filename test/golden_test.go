package crosstest

import (
	"bytes"
	"context"
	"encoding/hex"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kenshaw/kmsd/test/oracle"
)

var update = flag.Bool("update", false, "write the golden files from the C oracle")

// goldenDir is where the golden files live. It is in the root module, so
// that the unit tests of each package can read them.
const goldenDir = "../testdata/oracle"

// goldenPort is the port of the C server while it records. The bind ack holds
// the port as text, so a golden file needs the same port on every run.
const goldenPort = "21688"

// database is the product database that the C server reads while it
// records. It is the one that kmsd embeds, so that both answer from the same
// data.
const database = "../kmd/kmsd.kmd"

// workstation is the name that the C client sends. vlmcs picks a random name
// from the random numbers, and a fixed one reads better in a golden file.
const workstation = "kmsd.test"

// scenario is one recorded conversation between vlmcs and vlmcsd.
type scenario struct {
	name   string
	server []string
	client []string
}

var scenarios = []scenario{
	{"v4", nil, []string{"-4", "-n", "2", "-l", "20"}},
	{"v5", nil, []string{"-5", "-n", "2", "-l", "20"}},
	{"v6", nil, []string{"-6", "-n", "2", "-l", "20"}},
	{"v6-office", nil, []string{"-6", "-n", "1", "-l", "194"}},
	{"v4-office", nil, []string{"-4", "-n", "1", "-l", "143"}},
	// 207 is Office Professional Plus 2021 and 223 is Office Professional
	// Plus 2024, which D24 adds to the database.
	{"v6-office2021", nil, []string{"-6", "-n", "1", "-l", "207"}},
	{"v6-office2024", nil, []string{"-6", "-n", "1", "-l", "223"}},
	{"v6-ws2022", nil, []string{"-6", "-n", "1", "-l", "231"}},
	{"v6-ws2025", nil, []string{"-6", "-n", "1", "-l", "233"}},
	{"v6-client-ndr32", nil, []string{"-6", "-n", "2", "-l", "20", "-N0", "-B0"}},
	{"v6-server-ndr32", []string{"-N0", "-B0"}, []string{"-6", "-n", "2", "-l", "20"}},
	{"v6-whitelist", []string{"-K1"}, []string{"-6", "-n", "1", "-k", "11111111-2222-4333-8444-555555555555"}},
	{"v7", nil, []string{"-K", "7.0", "-n", "1", "-l", "20"}},
	{"v6-random-at-start", []string{"-r1"}, []string{"-6", "-n", "2", "-l", "20"}},
	{"v4-random-each-request", []string{"-r2", "-H", "9600"}, []string{"-4", "-n", "1", "-l", "143"}},
}

// TestTheGoldenFilesAreCurrent records every scenario with the C oracle and
// compares the result with the golden file. With -update it writes the
// golden files instead. A golden file holds bytes that C wrote, never bytes
// that Go wrote (D13).
func TestTheGoldenFilesAreCurrent(t *testing.T) {
	t.Parallel()
	o := build(t)
	kat, err := o.KnownAnswers(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	check(t, "known-answers.txt", append([]byte(header("kat")), kat...))
	for _, s := range scenarios {
		check(t, s.name+".txt", record(t, o, s))
	}
}

func check(t *testing.T, name string, got []byte) {
	t.Helper()
	path := filepath.Join(goldenDir, name)
	if *update {
		if err := os.MkdirAll(goldenDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v. Run go test -run TestTheGoldenFilesAreCurrent -update in the test module", path, err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s differs from what the C oracle writes now. Run the test with -update, and read the difference", path)
	}
}

func header(what string) string {
	return "# The C oracle wrote this file from vlmcsd at the reference commit (D13).\n" +
		"# Do not edit it. TestTheGoldenFilesAreCurrent in the test module writes it\n" +
		"# with -update, and fails when it is not current. Source: " + what + ".\n"
}

// record runs one scenario through the recorder and returns the golden file.
func record(t *testing.T, o *oracle.Oracle, s scenario) []byte {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	srv, err := o.StartServer(ctx, "127.0.0.1:"+goldenPort, oracle.ServerRand, append([]string{"-r0", "-j", database}, s.server...)...)
	if err != nil {
		t.Fatal(err)
	}
	rec, err := oracle.Record(ctx, srv.Addr)
	if err != nil {
		t.Fatal(err)
	}
	// vlmcs reads the database too, to find the product of -l.
	args := append([]string{"-w", workstation}, s.client...)
	out, err := o.RunClient(ctx, rec.Addr, oracle.ClientRand, append([]string{"-j", database}, args...)...)
	pdus := rec.Close()
	log := srv.Stop()
	t.Logf("%s: vlmcs said:\n%s\nvlmcsd said:\n%s", s.name, out, log)
	// vlmcs fails in some scenarios on purpose, for example when the server
	// refuses the request. It must still send something.
	if len(pdus) == 0 {
		t.Fatalf("%s: vlmcs sent nothing: %v", s.name, err)
	}
	var b strings.Builder
	b.WriteString(header("scenario " + s.name))
	fmt.Fprintf(&b, "server vlmcsd -r0 -j kmd/kmsd.kmd %s\n", strings.Join(s.server, " "))
	fmt.Fprintf(&b, "client vlmcs -j kmd/kmsd.kmd %s\n", strings.Join(args, " "))
	fmt.Fprintf(&b, "time %d\nserverrand %d\nclientrand %d\nport %s\n", oracle.Time, oracle.ServerRand, oracle.ClientRand, goldenPort)
	for _, p := range pdus {
		dir := "S"
		if p.FromClient {
			dir = "C"
		}
		fmt.Fprintf(&b, "%s %s\n", dir, hex.EncodeToString(p.Bytes))
	}
	return []byte(b.String())
}

func build(t *testing.T) *oracle.Oracle {
	t.Helper()
	o, err := oracle.Shared(t.Context())
	if err != nil {
		if _, uerr := oracle.Upstream(); uerr != nil && os.Getenv("KMSD_REQUIRE_ORACLE") == "" {
			t.Skip(uerr)
		}
		t.Fatal(err)
	}
	return o
}
