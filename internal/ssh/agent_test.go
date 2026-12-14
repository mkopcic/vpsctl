package sshclient

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
)

// TestMain iskljucuje pravi agent sustava za sve testove u paketu — inace bi
// rezultat ovisio o tome koje kljuceve developer ima ucitane (ssh-add).
func TestMain(m *testing.M) {
	dialAgent = noAgent
	os.Exit(m.Run())
}

func noAgent() (io.ReadWriteCloser, error) {
	return nil, errors.New("nema agenta (test)")
}

// useAgent podmece agent u memoriji s danim kljucevima.
func useAgent(t *testing.T, keys ...any) {
	t.Helper()
	keyring := agent.NewKeyring()
	for _, k := range keys {
		if err := keyring.Add(agent.AddedKey{PrivateKey: k}); err != nil {
			t.Fatal(err)
		}
	}
	dialAgent = func() (io.ReadWriteCloser, error) {
		client, server := net.Pipe()
		go agent.ServeAgent(keyring, server)
		return client, nil
	}
	t.Cleanup(func() { dialAgent = noAgent })
}

func newKey(t *testing.T) ed25519.PrivateKey {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return priv
}

// keyOnlyConfig: bez passworda i bez prompta — jedini put je agent.
func keyOnlyConfig(srv *testServer) Config {
	cfg := srv.cfg
	cfg.Password = ""
	cfg.NoPrompt = true
	return cfg
}

func TestDial_Agent(t *testing.T) {
	srv := trusted(t)
	// Server prihvaca srv.clientKey; agent ima i jedan nepoznat kljuc
	useAgent(t, newKey(t), srv.clientPrivate)

	res, err := RunCommand(t.Context(), keyOnlyConfig(srv), "hello")
	if err != nil {
		t.Fatalf("auth preko agenta nije uspio: %v", err)
	}
	if res.Stdout != "out\n" {
		t.Errorf("Stdout = %q", res.Stdout)
	}
}

func TestDial_NoAgentNoPassword(t *testing.T) {
	srv := trusted(t)

	_, err := RunCommand(t.Context(), keyOnlyConfig(srv), "hello")
	if err == nil {
		t.Fatal("bez agenta, kljuca i passworda auth mora pasti")
	}
}

func TestDial_PassphraseKeyViaAgent(t *testing.T) {
	srv := trusted(t)

	// Kljuc s passphraseom na disku — vpsctl ga ne moze otkljucati sam...
	dir := t.TempDir()
	keyPath := filepath.Join(dir, "id_ed25519")
	block, err := ssh.MarshalPrivateKeyWithPassphrase(srv.clientPrivate, "", []byte("tajna-fraza"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyPath, pem.EncodeToMemory(block), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadKey(keyPath); err == nil {
		t.Fatal("ocekivano: kljuc s passphraseom se ne ucitava bez fraze")
	}

	// ...ali agent ga ima otkljucanog (ssh-add)
	useAgent(t, srv.clientPrivate)
	cfg := keyOnlyConfig(srv)
	cfg.Key = keyPath

	if _, err := RunCommand(t.Context(), cfg, "hello"); err != nil {
		t.Fatalf("kljuc s passphraseom preko agenta: %v", err)
	}
}

func TestPreferFirst(t *testing.T) {
	a, _ := ssh.NewSignerFromKey(newKey(t))
	b, _ := ssh.NewSignerFromKey(newKey(t))
	c, _ := ssh.NewSignerFromKey(newKey(t))

	got := preferFirst([]ssh.Signer{a, b, c}, c.PublicKey())
	if got[0] != c || got[1] != a || got[2] != b {
		t.Error("trazeni kljuc mora biti prvi, ostali u istom redoslijedu")
	}

	if got := preferFirst([]ssh.Signer{a, b}, nil); got[0] != a || got[1] != b {
		t.Error("bez .pub redoslijed se ne mijenja")
	}
}

func TestReadPublicKey(t *testing.T) {
	signer, _ := ssh.NewSignerFromKey(newKey(t))
	path := filepath.Join(t.TempDir(), "id.pub")
	if err := os.WriteFile(path, ssh.MarshalAuthorizedKey(signer.PublicKey()), 0o600); err != nil {
		t.Fatal(err)
	}

	pub := readPublicKey(path)
	if pub == nil || string(pub.Marshal()) != string(signer.PublicKey().Marshal()) {
		t.Error("procitani .pub se ne poklapa")
	}
	if readPublicKey(".pub") != nil || readPublicKey(filepath.Join(t.TempDir(), "nema.pub")) != nil {
		t.Error("nepostojeci .pub mora vratiti nil")
	}
}
