package facts

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mkopcic/vpsctl/internal/host"
)

// fixture cita snimljeni izlaz komande iz testdata/
func fixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestParseOSRelease(t *testing.T) {
	tests := []struct {
		file       string
		id         string
		version    string
		family     Family
		prettyName string
	}{
		{"os-release-debian12", "debian", "12", Debian, "Debian GNU/Linux 12 (bookworm)"},
		{"os-release-ubuntu2404", "ubuntu", "24.04", Debian, "Ubuntu 24.04.1 LTS"},
		{"os-release-almalinux9", "almalinux", "9.4", RHEL, "AlmaLinux 9.4 (Seafoam Ocelot)"},
		{"os-release-alpine", "alpine", "3.20.3", Unknown, "Alpine Linux v3.20"},
	}

	for _, tt := range tests {
		t.Run(tt.file, func(t *testing.T) {
			got := ParseOSRelease(fixture(t, tt.file))
			want := OS{ID: tt.id, VersionID: tt.version, PrettyName: tt.prettyName, Family: tt.family}
			if got != want {
				t.Errorf("got %+v\nwant %+v", got, want)
			}
		})
	}
}

func TestParseOSReleaseIDLike(t *testing.T) {
	// Distro koju ne znamo po imenu, ali ID_LIKE kaze da je RHEL obitelj
	got := ParseOSRelease("ID=\"cloudlinux\"\nID_LIKE='rhel fedora centos'\n")
	if got.Family != RHEL {
		t.Errorf("Family = %q, want %q", got.Family, RHEL)
	}
}

func TestParsePHPDebian(t *testing.T) {
	got := ParsePHP(fixture(t, "php-debian-virtualmin"))

	if v := versions(got); !slices.Equal(v, []string{"8.1.31", "8.2.26", "8.3.14"}) {
		t.Fatalf("verzije = %v", v)
	}

	// /usr/bin/php je symlink na php8.3 — mora biti spojen, ne duplikat
	php83 := got[2]
	if !php83.Default {
		t.Error("8.3 mora biti default (php u PATH-u)")
	}
	if !slices.Equal(php83.Paths, []string{"/usr/bin/php", "/usr/bin/php8.3"}) {
		t.Errorf("8.3 Paths = %v", php83.Paths)
	}
	if php83.Minor() != "8.3" {
		t.Errorf("Minor() = %q", php83.Minor())
	}
	if got[0].Default || got[1].Default {
		t.Error("samo jedna verzija smije biti default")
	}
}

func TestParsePHPCWP(t *testing.T) {
	got := ParsePHP(fixture(t, "php-cwp"))

	// php-fpm83 nema verziju (binary se ne pokrece) — preskocen
	if v := versions(got); !slices.Equal(v, []string{"7.4.33", "8.1.31", "8.2.26"}) {
		t.Fatalf("verzije = %v", v)
	}
	if got[0].Binary != "/usr/local/bin/php" || !got[0].Default {
		t.Errorf("CWP glavni PHP = %+v", got[0])
	}
}

func TestParsePHPEmpty(t *testing.T) {
	if got := ParsePHP(""); len(got) != 0 {
		t.Errorf("server bez PHP-a: got %+v", got)
	}
}

func TestCompareVersions(t *testing.T) {
	tests := []struct {
		a, b string
		want int // samo predznak
	}{
		{"8.3.14", "8.3.14", 0},
		{"8.10.0", "8.3.0", 1}, // string usporedba bi ovdje pogrijesila
		{"7.4", "8.1.0", -1},
		{"8.3", "8.3.0", 0},
	}
	for _, tt := range tests {
		got := compareVersions(tt.a, tt.b)
		if sign(got) != tt.want {
			t.Errorf("compareVersions(%q, %q) = %d, want predznak %d", tt.a, tt.b, got, tt.want)
		}
	}
}

func TestGather(t *testing.T) {
	h := &host.Fake{
		HostName: "mellon",
		Responses: map[string]host.Result{
			OSReleaseCmd: {Stdout: fixture(t, "os-release-debian12")},
			PanelCmd:     {Stdout: "virtualmin\n"},
			PHPCmd:       {Stdout: fixture(t, "php-debian-virtualmin")},
		},
	}

	f, err := Gather(context.Background(), h)
	if err != nil {
		t.Fatal(err)
	}
	if f.OS.Family != Debian || f.Panel != Virtualmin || len(f.PHP) != 3 {
		t.Errorf("Gather = %+v", f)
	}

	// Detect pravilo: inventory nikad ne mijenja server
	for _, c := range h.Calls() {
		for _, bad := range []string{"apt", "yum", "dnf", "systemctl", "rm ", "install"} {
			if strings.Contains(c, bad) {
				t.Errorf("read-only komanda sadrzi %q: %s", bad, c)
			}
		}
	}
}

func TestGatherNoOSRelease(t *testing.T) {
	// Stari ili cudni server bez /etc/os-release — nije greska, OS je unknown
	h := &host.Fake{Responses: map[string]host.Result{
		OSReleaseCmd: {Stderr: "No such file or directory", ExitCode: 1},
		PanelCmd:     {Stdout: "none\n"},
		PHPCmd:       {},
	}}

	f, err := Gather(context.Background(), h)
	if err != nil {
		t.Fatal(err)
	}
	if f.OS.Family != Unknown || f.Panel != NoPanel || len(f.PHP) != 0 {
		t.Errorf("Gather = %+v", f)
	}
}

func TestGatherConnectionError(t *testing.T) {
	connErr := errors.New("connection reset by peer")
	h := &host.Fake{
		Responses: map[string]host.Result{OSReleaseCmd: {Stdout: "ID=debian\n"}},
		Errors:    map[string]error{PanelCmd: connErr},
	}

	_, err := Gather(context.Background(), h)
	if !errors.Is(err, connErr) {
		t.Errorf("err = %v, ocekivan wrap od %v", err, connErr)
	}
}

func versions(list []PHP) []string {
	var v []string
	for _, p := range list {
		v = append(v, p.Version)
	}
	return v
}

func sign(n int) int {
	switch {
	case n > 0:
		return 1
	case n < 0:
		return -1
	}
	return 0
}

func TestParsePHPCRLF(t *testing.T) {
	// Isti izlaz kao na Debianu, ali s Windows zavrsecima redaka
	got := ParsePHP(strings.ReplaceAll(fixture(t, "php-debian-virtualmin"), "\n", "\r\n"))
	if len(got) != 3 || !got[2].Default || got[2].Binary != "/usr/bin/php8.3" {
		t.Errorf("CRLF ulaz: got %+v", got)
	}
}
