package host

import (
	"context"
	"errors"
	"testing"
)

func TestFake(t *testing.T) {
	connErr := errors.New("connection reset")
	f := &Fake{
		HostName: "test",
		Responses: map[string]Result{
			"echo hi":        {Stdout: "hi\n"},
			"command -v foo": {ExitCode: 1},
		},
		Errors: map[string]error{"uptime": connErr},
	}
	ctx := context.Background()

	if res, err := f.Run(ctx, "echo hi"); err != nil || res.Stdout != "hi\n" || !res.OK() {
		t.Errorf("echo hi = %+v, %v", res, err)
	}

	// exit != 0 nije error — isto ponasanje kao SSH host
	if res, err := f.Run(ctx, "command -v foo"); err != nil || res.OK() {
		t.Errorf("command -v foo = %+v, %v; ocekivan exit 1 bez errora", res, err)
	}

	if _, err := f.Run(ctx, "uptime"); !errors.Is(err, connErr) {
		t.Errorf("uptime err = %v, ocekivan %v", err, connErr)
	}

	if _, err := f.Run(ctx, "nepoznato"); err == nil {
		t.Error("komanda bez odgovora mora vratiti error")
	}

	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := f.Run(cancelled, "echo hi"); !errors.Is(err, context.Canceled) {
		t.Errorf("prekinut context: err = %v", err)
	}

	want := []string{"echo hi", "command -v foo", "uptime", "nepoznato", "echo hi"}
	got := f.Calls()
	if len(got) != len(want) {
		t.Fatalf("Calls() = %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("Calls()[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}
