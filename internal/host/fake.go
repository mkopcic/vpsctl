package host

import (
	"context"
	"fmt"
	"sync"
)

// Provjera u vrijeme kompajliranja da oba tipa zadovoljavaju interface.
// Ako netko promijeni potpis Run, build pada ovdje, a ne negdje u testu.
var (
	_ Host = (*SSH)(nil)
	_ Host = (*Fake)(nil)
)

// Fake je Host za testove: za svaku komandu vraca unaprijed zadan odgovor.
//
// Komanda bez odgovora vraca error, ne prazan Result. Tako test odmah pada
// ako se komanda u kodu promijeni (typo, novi flag), umjesto da tiho
// "prode" s praznim outputom.
type Fake struct {
	HostName  string
	Responses map[string]Result
	// Errors simulira komande koje nisu izvrsene (konekcija pala, timeout).
	Errors map[string]error

	mu    sync.Mutex
	calls []string
}

func (f *Fake) Name() string {
	return f.HostName
}

func (f *Fake) Run(ctx context.Context, cmd string) (Result, error) {
	f.mu.Lock()
	f.calls = append(f.calls, cmd)
	f.mu.Unlock()

	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	if err, ok := f.Errors[cmd]; ok {
		return Result{}, err
	}
	if res, ok := f.Responses[cmd]; ok {
		return res, nil
	}
	return Result{}, fmt.Errorf("fake host %q: nema odgovora za komandu %q", f.HostName, cmd)
}

// Calls vraca komande koje su pokrenute, redom. Sluzi testovima koji
// provjeravaju da Detect nista ne mijenja (nema apt/yum/systemctl restart...).
func (f *Fake) Calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.calls...)
}
