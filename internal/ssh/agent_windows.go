package sshclient

import (
	"io"
	"os"
	"strings"
)

// Windows OpenSSH agent (servis "ssh-agent") slusa na ovom named pipeu.
const windowsAgentPipe = `\\.\pipe\openssh-ssh-agent`

// dialSystemAgent otvara named pipe agenta. Named pipe se na Windowsu otvara
// kao obican fajl — nije potreban go-winio. Agent protokol je zahtjev-odgovor,
// pa blokirajuci Read/Write ne smeta.
//
// SSH_AUTH_SOCK se postuje samo ako pokazuje na pipe; Git Bash zna postaviti
// unix socket path koji Windows proces ne moze otvoriti.
func dialSystemAgent() (io.ReadWriteCloser, error) {
	pipe := windowsAgentPipe
	if p := os.Getenv("SSH_AUTH_SOCK"); strings.HasPrefix(p, `\\.\pipe\`) {
		pipe = p
	}
	return os.OpenFile(pipe, os.O_RDWR, 0)
}
