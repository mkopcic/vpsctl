package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testServers() *Config {
	return &Config{Servers: []Server{{Name: "mellon"}, {Name: "fitapp"}}}
}

func TestLoadApps(t *testing.T) {
	dir := t.TempDir()
	yaml := `apps:
  - name: rezervacije
    server: mellon
    panel_user: mellonwe
    path: /home/mellonwe/apps/rezervacije
    domain: rezervacije.mellon.hr
    php: "8.3"
    db:
      engine: mariadb
      name: rezervacije
    requires: [mariadb, redis, "node:22"]
    workers:
      - name: queue
        command: artisan queue:work --sleep=3 --tries=3
`
	if err := os.WriteFile(filepath.Join(dir, "apps.yaml"), []byte(yaml), 0600); err != nil {
		t.Fatal(err)
	}
	// Bez VPSCTL_APPS: apps.yaml se trazi pored servers.yaml
	t.Setenv("VPSCTL_CONFIG", filepath.Join(dir, "servers.yaml"))
	t.Setenv("VPSCTL_APPS", "")

	apps, err := LoadApps(testServers())
	if err != nil {
		t.Fatalf("LoadApps: %v", err)
	}
	app, ok := apps.Find("rezervacije")
	if !ok {
		t.Fatal("app nije pronadjen")
	}
	if app.PanelUser != "mellonwe" || app.PHP != "8.3" || app.DB.Engine != "mariadb" || app.Domain != "rezervacije.mellon.hr" {
		t.Errorf("krivo ucitan app: %+v", app)
	}
	if len(app.Requires) != 3 || app.Requires[2] != "node:22" {
		t.Errorf("Requires = %v", app.Requires)
	}
	if len(app.Workers) != 1 || app.Workers[0].Name != "queue" {
		t.Errorf("Workers = %+v", app.Workers)
	}
}

func TestAppsPathEnv(t *testing.T) {
	t.Setenv("VPSCTL_APPS", "/etc/vpsctl/apps.yaml")
	if got := AppsPath(); got != "/etc/vpsctl/apps.yaml" {
		t.Errorf("AppsPath() = %q", got)
	}
}

func TestAppsValidate(t *testing.T) {
	ok := App{Name: "app", Server: "mellon", PanelUser: "mellonwe", Path: "/home/mellonwe/app", PHP: "8.3"}

	tests := []struct {
		name    string
		change  func(*App)
		wantErr string
	}{
		{"ispravan", func(a *App) {}, ""},
		{"bez php", func(a *App) { a.PHP = "" }, ""},
		{"nepoznat server", func(a *App) { a.Server = "nema" }, "ne postoji u servers.yaml"},
		{"relativan path", func(a *App) { a.Path = "apps/app" }, "apsolutan"},
		{"shell u pathu", func(a *App) { a.Path = "/home/x; rm -rf /" }, "shell znakova"},
		{"shell u useru", func(a *App) { a.PanelUser = "root;id" }, "panel_user"},
		{"puna php verzija", func(a *App) { a.PHP = "8.3.14" }, "minor verzija"},
		{"krivi engine", func(a *App) { a.DB.Engine = "oracle" }, "db.engine"},
		{"veliko slovo u imenu", func(a *App) { a.Name = "App" }, "name"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			app := ok
			tt.change(&app)
			err := (&Apps{Apps: []App{app}}).Validate(testServers())

			if tt.wantErr == "" {
				if err != nil {
					t.Errorf("neocekivana greska: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("err = %v, ocekivano da sadrzi %q", err, tt.wantErr)
			}
		})
	}
}

func TestAppsValidateDuplicateAndAllErrors(t *testing.T) {
	a := App{Name: "x", Server: "mellon", PanelUser: "u", Path: "/x"}
	b := a
	b.Server = "nema"

	err := (&Apps{Apps: []App{a, b}}).Validate(testServers())
	if err == nil {
		t.Fatal("ocekivana greska")
	}
	// Obje greske u jednom prolazu, ne samo prva
	for _, want := range []string{"duplikat", "ne postoji"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("err ne sadrzi %q: %v", want, err)
		}
	}
}
