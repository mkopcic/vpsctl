// Package facts skuplja osnovne cinjenice o serveru: OS obitelj, panel i
// instalirane PHP verzije. Sve je read-only — nijedna komanda ovdje ne
// mijenja server. Na tim cinjenicama kasnije biraju recepti (stack) i panel
// adapteri (Virtualmin / CWP).
package facts

import (
	"bufio"
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/mkopcic/vpsctl/internal/host"
)

// Komande su exportane da ih testovi mogu koristiti kao kljuc u Fake hostu.
const (
	OSReleaseCmd = "cat /etc/os-release"

	// Virtualmin je u /usr/sbin, koji nije u PATH-u svakog usera — zato i -x.
	PanelCmd = `if [ -x /usr/sbin/virtualmin ] || command -v virtualmin >/dev/null 2>&1; then echo virtualmin; ` +
		`elif [ -d /usr/local/cwpsrv ]; then echo cwp; ` +
		`else echo none; fi`

	// PHPCmd trazi PHP binaryje na mjestima koja koriste paneli i repoi:
	//   /usr/bin/php8.3               Debian/Ubuntu (ondrej PPA / sury)
	//   /usr/bin/php84                RHEL + Remi (symlink u /opt/remi)
	//   /opt/remi/php83/root/usr/bin  RHEL + Remi SCL (Virtualmin)
	//   /opt/alt/php-fpm83/usr/bin    CWP PHP-FPM selector
	//   /usr/local/bin/php            CWP glavni PHP (kompajliran)
	// Glob je namjerno uzak: php[0-9]* bi uhvatio i php84-cgi, koji na -r
	// ispise usage umjesto verzije.
	// Za svaki ispise: path, stvarni path (readlink -f) i verziju.
	// -n preskace php.ini — ekstenzija koja ne moze uci ne smije pokvariti
	// ispis verzije. Glob koji nista ne nade ostane doslovan i padne na -x.
	// Prvi redak "default <path>" je `php` iz PATH-a, ako postoji.
	PHPCmd = `d=$(command -v php 2>/dev/null) && printf 'default\t%s\n' "$(readlink -f "$d")"; ` +
		`for b in /usr/bin/php /usr/local/bin/php /usr/bin/php[0-9] /usr/bin/php[0-9][0-9] /usr/bin/php[0-9].[0-9] /usr/bin/php[0-9].[0-9][0-9] /opt/remi/php*/root/usr/bin/php /opt/alt/php*/usr/bin/php; do ` +
		`[ -x "$b" ] || continue; ` +
		`printf '%s\t%s\t%s\n' "$b" "$(readlink -f "$b")" "$("$b" -n -r 'echo PHP_VERSION;' 2>/dev/null)"; ` +
		`done`
)

// Family je obitelj distribucije — odreduje package manager i putanje.
type Family string

const (
	Debian  Family = "debian" // apt: Debian, Ubuntu
	RHEL    Family = "rhel"   // dnf/yum: AlmaLinux, Rocky, CentOS
	Unknown Family = "unknown"
)

// Panel je hosting panel na serveru.
type Panel string

const (
	Virtualmin Panel = "virtualmin"
	CWP        Panel = "cwp"
	NoPanel    Panel = "none"
)

type OS struct {
	ID         string `json:"id"`          // "debian", "almalinux"...
	VersionID  string `json:"version_id"`  // "12", "9.4"
	PrettyName string `json:"pretty_name"` // "Debian GNU/Linux 12 (bookworm)"
	Family     Family `json:"family"`
}

// PHP je jedna instalirana PHP verzija.
type PHP struct {
	Version string `json:"version"` // puna verzija, npr. "8.3.14"
	Binary  string `json:"binary"`  // stvarni path (bez symlinkova)
	// Paths su svi pronadjeni pathovi koji vode na ovaj binary
	// (npr. /usr/bin/php i /usr/bin/php8.3 na Debianu).
	Paths []string `json:"paths"`
	// Default je true ako je ovo `php` iz PATH-a. Pravilo: deploy nikad ne
	// koristi golo `php`, nego binary appa — ali korisno je znati koji je.
	Default bool `json:"default"`
}

// Minor vraca "8.3" iz "8.3.14" — tako se PHP navodi u apps.yaml.
func (p PHP) Minor() string {
	parts := strings.SplitN(p.Version, ".", 3)
	if len(parts) < 2 {
		return p.Version
	}
	return parts[0] + "." + parts[1]
}

// Facts su cinjenice o jednom serveru.
type Facts struct {
	OS    OS    `json:"os"`
	Panel Panel `json:"panel"`
	PHP   []PHP `json:"php"` // sortirano po verziji, najstarija prva
}

// Gather skuplja facts. Vraca error samo ako komandu nije bilo moguce
// izvrsiti (konekcija, timeout) — server bez PHP-a ili s nepoznatim OS-om
// je validan odgovor, ne greska.
func Gather(ctx context.Context, h host.Host) (Facts, error) {
	var f Facts

	res, err := h.Run(ctx, OSReleaseCmd)
	if err != nil {
		return f, fmt.Errorf("os-release: %w", err)
	}
	f.OS = OS{Family: Unknown}
	if res.OK() {
		f.OS = ParseOSRelease(res.Stdout)
	}

	res, err = h.Run(ctx, PanelCmd)
	if err != nil {
		return f, fmt.Errorf("panel: %w", err)
	}
	f.Panel = parsePanel(res.Stdout)

	res, err = h.Run(ctx, PHPCmd)
	if err != nil {
		return f, fmt.Errorf("php: %w", err)
	}
	f.PHP = ParsePHP(res.Stdout)

	return f, nil
}

// ParseOSRelease parsira /etc/os-release (KEY=value, value moze biti u navodnicima).
func ParseOSRelease(s string) OS {
	vals := map[string]string{}
	sc := bufio.NewScanner(strings.NewReader(s))
	for sc.Scan() {
		key, val, ok := strings.Cut(strings.TrimSpace(sc.Text()), "=")
		if !ok || strings.HasPrefix(key, "#") {
			continue
		}
		vals[key] = unquote(val)
	}

	info := OS{
		ID:         vals["ID"],
		VersionID:  vals["VERSION_ID"],
		PrettyName: vals["PRETTY_NAME"],
		Family:     Unknown,
	}

	// ID_LIKE je lista: Rocky ima "rhel centos fedora", Ubuntu "debian".
	ids := append([]string{vals["ID"]}, strings.Fields(vals["ID_LIKE"])...)
	for _, id := range ids {
		switch id {
		case "debian", "ubuntu":
			info.Family = Debian
		case "rhel", "centos", "fedora", "almalinux", "rocky":
			info.Family = RHEL
		}
		if info.Family != Unknown {
			break
		}
	}
	return info
}

func unquote(v string) string {
	if len(v) >= 2 && v[0] == '"' {
		if u, err := strconv.Unquote(v); err == nil {
			return u
		}
	}
	if len(v) >= 2 && v[0] == '\'' && v[len(v)-1] == '\'' {
		return v[1 : len(v)-1]
	}
	return v
}

func parsePanel(s string) Panel {
	switch p := Panel(strings.TrimSpace(s)); p {
	case Virtualmin, CWP:
		return p
	default:
		return NoPanel
	}
}

// phpVersion prihvaca "8.3.14", "8.4.0RC1" — sve sto pocinje s X.Y.
var phpVersion = regexp.MustCompile(`^\d+\.\d+`)

// ParsePHP parsira izlaz PHPCmd. Vise pathova na isti binary
// (symlinkovi) spaja u jedan PHP. Binary bez verzije (pokvaren, ne pokrece
// se) preskace.
func ParsePHP(s string) []PHP {
	var defaultBin string
	var list []PHP
	byBinary := map[string]int{} // stvarni path -> index u list

	sc := bufio.NewScanner(strings.NewReader(s))
	for sc.Scan() {
		// TrimRight: fixture s CRLF (git autocrlf na Windowsu) bi inace
		// ostavio \r na zadnjem polju i "default" se ne bi poklopio.
		fields := strings.Split(strings.TrimRight(sc.Text(), "\r"), "\t")

		if len(fields) == 2 && fields[0] == "default" {
			defaultBin = fields[1]
			continue
		}
		if len(fields) != 3 {
			continue
		}

		path, binary, version := fields[0], fields[1], strings.TrimSpace(fields[2])
		if !phpVersion.MatchString(version) {
			continue // binary se ne pokrece ili nije CLI PHP
		}
		if i, ok := byBinary[binary]; ok {
			list[i].Paths = append(list[i].Paths, path)
			continue
		}
		byBinary[binary] = len(list)
		list = append(list, PHP{Version: version, Binary: binary, Paths: []string{path}})
	}

	for i := range list {
		list[i].Default = list[i].Binary == defaultBin
	}

	slices.SortStableFunc(list, func(a, b PHP) int {
		return compareVersions(a.Version, b.Version)
	})
	return list
}

// compareVersions usporeduje "8.3.14" i "8.10.0" numericki, dio po dio.
// Obicna usporedba stringova bi rekla da je 8.10 starija od 8.3.
func compareVersions(a, b string) int {
	ap, bp := strings.Split(a, "."), strings.Split(b, ".")
	for i := range max(len(ap), len(bp)) {
		var x, y int
		if i < len(ap) {
			x, _ = strconv.Atoi(ap[i])
		}
		if i < len(bp) {
			y, _ = strconv.Atoi(bp[i])
		}
		if x != y {
			return x - y
		}
	}
	return 0
}
