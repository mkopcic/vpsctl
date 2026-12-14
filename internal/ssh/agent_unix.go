//go:build !windows

package sshclient

import (
	"errors"
	"io"
	"net"
	"os"
)

// dialSystemAgent spaja se na agent iz SSH_AUTH_SOCK (OpenSSH, gpg-agent,
// 1Password...). U containeru/systemd servisu obicno nije postavljen — tada
// nema agenta i ostaju key/password iz configa.
func dialSystemAgent() (io.ReadWriteCloser, error) {
	sock := os.Getenv("SSH_AUTH_SOCK")
	if sock == "" {
		return nil, errors.New("SSH_AUTH_SOCK nije postavljen")
	}
	return net.Dial("unix", sock)
}
