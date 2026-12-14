package sshclient

import (
	"bytes"
	"io"
	"os"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
)

// dialAgent otvara konekciju prema ssh-agentu sustava (Windows: named pipe
// OpenSSH servisa, Unix: SSH_AUTH_SOCK). var da ga test moze zamijeniti
// agentom u memoriji.
var dialAgent = dialSystemAgent

// agentAuth vraca auth metodu preko ssh-agenta, ili nil ako agent ne radi.
// Kljuc s passphraseom vpsctl ne moze sam otkljucati (ParsePrivateKey
// trazi passphrase) — agent ga drzi otkljucanog nakon jednog `ssh-add`.
//
// Ako je u configu zadan key, a pored njega postoji key.pub, taj kljuc se
// nudi prvi. Server nakon MaxAuthTries (default 6) pokusaja prekida, pa
// pravi kljuc ne smije biti zadnji u agentu s puno kljuceva.
//
// Closer zatvara konekciju prema agentu — nakon handshakea vise ne treba.
func agentAuth(keyPath string) (ssh.AuthMethod, io.Closer) {
	conn, err := dialAgent()
	if err != nil {
		return nil, nil
	}

	client := agent.NewClient(conn)
	preferred := readPublicKey(keyPath + ".pub")

	signers := func() ([]ssh.Signer, error) {
		list, err := client.Signers()
		if err != nil {
			return nil, err
		}
		return preferFirst(list, preferred), nil
	}
	return ssh.PublicKeysCallback(signers), conn
}

// preferFirst stavlja signer ciji je javni kljuc pub na pocetak liste.
func preferFirst(signers []ssh.Signer, pub ssh.PublicKey) []ssh.Signer {
	if pub == nil {
		return signers
	}
	want := pub.Marshal()
	out := make([]ssh.Signer, 0, len(signers))
	var rest []ssh.Signer
	for _, s := range signers {
		if bytes.Equal(s.PublicKey().Marshal(), want) {
			out = append(out, s)
		} else {
			rest = append(rest, s)
		}
	}
	return append(out, rest...)
}

// readPublicKey cita OpenSSH .pub fajl. nil ako ga nema ili nije ispravan.
func readPublicKey(path string) ssh.PublicKey {
	if path == ".pub" {
		return nil // key nije zadan
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	pub, _, _, _, err := ssh.ParseAuthorizedKey(data)
	if err != nil {
		return nil
	}
	return pub
}
