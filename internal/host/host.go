// Package host je sve sto ostatak koda smije raditi sa serverom: pokrenuti
// komandu i dobiti rezultat. facts, stack i panel paketi rade samo s Host
// interfaceom — nikad izravno sa SSH-om — pa ih testovi vrte nad Fake hostom
// bez pravog servera.
package host

import (
	"context"
	"errors"

	sshclient "github.com/mkopcic/vpsctl/internal/ssh"
)

// Host je server na kojem mozemo pokretati komande.
type Host interface {
	// Name je ime servera iz servers.yaml — za poruke i ispis.
	Name() string

	// Run izvrsava jednu komandu.
	//
	// error znaci da komanda NIJE izvrsena do kraja: konekcija, timeout,
	// Ctrl+C. Exit code != 0 NIJE error — za Detect je "command -v redis-server"
	// s exit 1 sasvim normalan odgovor ("nije instalirano"), pa ga citas iz
	// Result.ExitCode umjesto da ga lovis kroz errors.As.
	Run(ctx context.Context, cmd string) (Result, error)
}

// Result je ishod jedne komande. Stdout i stderr su odvojeni jer Detect
// parsira samo stdout, a stderr sluzi za poruke korisniku.
type Result struct {
	Stdout   string
	Stderr   string
	ExitCode int
}

// OK je true ako je komanda zavrsila s exit 0.
func (r Result) OK() bool {
	return r.ExitCode == 0
}

// SSH je Host preko jedne trajne SSH konekcije.
// Svaki Run otvara novu session na istoj konekciji — inventory i doctor
// pokrecu desetke komandi, a handshake i auth rade se samo jednom.
type SSH struct {
	name   string
	client *sshclient.Client
}

// Dial otvara konekciju prema serveru. Pozivatelj mora zvati Close.
func Dial(ctx context.Context, name string, cfg sshclient.Config) (*SSH, error) {
	client, err := sshclient.Dial(ctx, cfg)
	if err != nil {
		return nil, err
	}
	return &SSH{name: name, client: client}, nil
}

func (h *SSH) Name() string {
	return h.name
}

func (h *SSH) Run(ctx context.Context, cmd string) (Result, error) {
	res, err := h.client.Run(ctx, cmd)
	out := Result{Stdout: res.Stdout, Stderr: res.Stderr, ExitCode: res.ExitCode}

	// sshclient vraca *ExitError za exit != 0. Ovdje to nije greska
	// (vidi komentar na Host.Run) — exit code je vec u Resultu.
	if _, ok := errors.AsType[*sshclient.ExitError](err); ok {
		return out, nil
	}
	return out, err
}

func (h *SSH) Close() error {
	return h.client.Close()
}
