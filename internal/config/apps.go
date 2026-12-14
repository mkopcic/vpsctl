package config

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/spf13/viper"
)

// App je jedan app na serveru — sto mu treba i gdje zivi.
// Vidi docs/stack-komponente.md, §1.
type App struct {
	Name string `mapstructure:"name"`
	// Server je ime unosa iz servers.yaml. Na CWP/Virtualminu je to unos
	// koji se spaja kao vlasnik appa (panel user), ili root unos istog servera.
	Server string `mapstructure:"server"`
	// PanelUser je vlasnik domene u panelu. Composer, artisan i git idu
	// uvijek kao on, nikad kao root.
	PanelUser string `mapstructure:"panel_user"`
	// Path je root Laravel projekta (gdje je artisan), apsolutan.
	Path   string `mapstructure:"path"`
	Domain string `mapstructure:"domain"`
	// PHP je minor verzija ("8.3"). Na CWP-u ista minor verzija postoji
	// vise puta (/usr/local/bin, /opt/alt, Remi) — tocan binary odreduje
	// panel adapter iz FPM poola appa.
	PHP      string   `mapstructure:"php"`
	DB       AppDB    `mapstructure:"db"`
	Requires []string `mapstructure:"requires"`
	Workers  []Worker `mapstructure:"workers"`
}

type AppDB struct {
	Engine string `mapstructure:"engine"` // mariadb | mysql | pgsql | sqlite
	Name   string `mapstructure:"name"`
}

type Worker struct {
	Name    string `mapstructure:"name"`
	Command string `mapstructure:"command"`
}

type Apps struct {
	Apps []App `mapstructure:"apps"`
}

// Find vraca app po imenu.
func (a *Apps) Find(name string) (App, bool) {
	for _, app := range a.Apps {
		if app.Name == name {
			return app, true
		}
	}
	return App{}, false
}

// AppsPath vraca put do apps.yaml: VPSCTL_APPS, inace apps.yaml u istom
// direktoriju kao servers.yaml (pa VPSCTL_CONFIG pomakne oba odjednom).
func AppsPath() string {
	if p := os.Getenv("VPSCTL_APPS"); p != "" {
		return p
	}
	return filepath.Join(filepath.Dir(Path()), "apps.yaml")
}

// LoadApps ucitava apps.yaml i provjerava ga protiv servera iz servers.yaml.
func LoadApps(servers *Config) (*Apps, error) {
	v := viper.New()
	v.SetConfigFile(AppsPath())
	if err := v.ReadInConfig(); err != nil {
		return nil, err
	}

	var apps Apps
	if err := v.Unmarshal(&apps); err != nil {
		return nil, err
	}
	if err := apps.Validate(servers); err != nil {
		return nil, fmt.Errorf("%s: %w", AppsPath(), err)
	}
	return &apps, nil
}

var (
	appName   = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)
	phpMinor  = regexp.MustCompile(`^\d+\.\d+$`)
	unixUser  = regexp.MustCompile(`^[a-z_][a-z0-9_-]*$`)
	dbEngines = map[string]bool{"": true, "mariadb": true, "mysql": true, "pgsql": true, "sqlite": true}
)

// Validate vraca sve greske odjednom (errors.Join), ne samo prvu — u
// configu s 20 appova ne zelis popravljati jednu po jednu.
func (a *Apps) Validate(servers *Config) error {
	var errs []error
	seen := map[string]bool{}

	for i, app := range a.Apps {
		where := fmt.Sprintf("apps[%d] %q", i, app.Name)
		bad := func(format string, args ...any) {
			errs = append(errs, fmt.Errorf("%s: "+format, append([]any{where}, args...)...))
		}

		if !appName.MatchString(app.Name) {
			bad("name mora biti mala slova, brojke, . _ -")
		}
		if seen[app.Name] {
			bad("duplikat imena")
		}
		seen[app.Name] = true

		if _, ok := servers.Find(app.Server); !ok {
			bad("server %q ne postoji u servers.yaml", app.Server)
		}
		// panel_user i path idu u shell komande (sudo -u, cd) — zato strogo
		if !unixUser.MatchString(app.PanelUser) {
			bad("panel_user %q nije ispravno ime usera", app.PanelUser)
		}
		if !path.IsAbs(app.Path) || strings.ContainsAny(app.Path, " '\"$`;&|\\") {
			bad("path %q mora biti apsolutan, bez razmaka i shell znakova", app.Path)
		}
		if app.PHP != "" && !phpMinor.MatchString(app.PHP) {
			bad("php %q mora biti minor verzija, npr. \"8.3\"", app.PHP)
		}
		if !dbEngines[app.DB.Engine] {
			bad("db.engine %q — dozvoljeno: mariadb, mysql, pgsql, sqlite", app.DB.Engine)
		}
	}
	return errors.Join(errs...)
}
