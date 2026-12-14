# vpsctl

> CLI alat za upravljanje VPS serverima, pisan u Go-u.

---

## Quick start

```bash
git clone https://github.com/mkopcic/vpsctl
cd vpsctl
cp configs/servers.example.yaml configs/servers.yaml
go build -o vpsctl.exe .
```

---

## CLI komande

| Komanda | Opis |
|---|---|
| `vpsctl version` | Ispisi verziju |
| `vpsctl list` | Listaj sve konfigurirane servere |
| `vpsctl ping` | TCP ping svih servera s latencijom |
| `vpsctl exec <server\|all> <cmd>` | Izvrsi komandu na jednom ili svim serverima |
| `vpsctl update <server\|all>` | System update (apt/yum/apk) |
| `vpsctl restart <server\|all> <servis>` | Restart systemd servisa |
| `vpsctl history [server]` | Prikazi job history iz baze |
| `vpsctl trust <server\|all>` | Dodaj host kljuc servera u known_hosts |
| `vpsctl certs [domena...]` | Provjeri TLS certifikate (istek, lanac, domena) |
| `vpsctl inventory [server\|all] [--json]` | OS, panel i PHP verzije (read-only) |
| `vpsctl serve` | Pokreni HTTP API server + Web UI |

### Primjeri

```bash
vpsctl list
vpsctl ping
vpsctl exec mellon "uptime"
vpsctl exec all "df -h"
vpsctl update mellon
vpsctl restart mellon nginx
vpsctl history
vpsctl history mellon --limit 50
vpsctl trust mellon
vpsctl certs
vpsctl inventory mellon
vpsctl inventory --json
vpsctl serve
vpsctl serve --port 9000
```

---

## Web UI

```bash
vpsctl serve
# otvori link koji ispise: http://127.0.0.1:8080/ui/#token=...
```

Server po defaultu slusa samo na `127.0.0.1`. UI zapamti token iz linka; ako ga
nema, pita za njega pri prvom API pozivu.

Embedded u binary — nema eksternih fajlova. Cetiri taba:

- **Servers** — tablica svih servera, Ping All s latencijama
- **Execute** — SSH exec, Quick Update, Quick Restart
- **History** — job history iz SQLite, filter po serveru
- **API** — dokumentacija svih endpointa s curl primjerima

---

## REST API

| Metoda | Endpoint | Body / Params | Opis |
|---|---|---|---|
| GET | `/servers` | — | Lista svih servera |
| GET | `/servers/ping` | — | TCP ping s latencijom |
| POST | `/servers/exec` | `{"server":"mellon","command":"uptime"}` | SSH exec |
| POST | `/servers/update` | `{"server":"all"}` | System update |
| POST | `/servers/restart` | `{"server":"mellon","service":"nginx"}` | Restart servisa |
| GET | `/jobs` | `?server=mellon&limit=20` | Job history |
| GET | `/healthz` | — | Proces je ziv (bez tokena) |
| GET | `/readyz` | — | Baza je otvorena (bez tokena) |

### API token

API izvrsava komande na svim serverima, pa svaki request (osim `/healthz` i
`/readyz`) trazi token:

```bash
curl -H "Authorization: Bearer $VPSCTL_API_TOKEN" http://127.0.0.1:8080/servers
```

- `VPSCTL_API_TOKEN` postavljen — vrijedi taj token.
- Nije postavljen, server na loopbacku — generira se novi pri svakom
  pokretanju i ispise u terminal.
- Nije postavljen, server na drugoj adresi (`--listen 0.0.0.0`) — `serve`
  odbija startati.

Ne izlazi API na javni port ni s tokenom: promet je obican HTTP. Pristup s
drugog racunala ide kroz SSH tunel ili WireGuard.

`serve` nema interaktivni upis passworda — serveri moraju imati `key:` ili
`password:` u configu.

---

## Konfiguracija

```yaml
servers:
  - name: mellon
    host: mellon.hr
    port: 2222
    user: mellonwe
    password: tajna

  - name: web-server
    host: example.com
    port: 22
    user: root
    key: C:/Users/ime/.ssh/id_rsa
```

> `servers.yaml` nije na gitu. Koristi `servers.example.yaml` kao predlozak.

`apps.yaml` opisuje appove (server, panel user, path, PHP, baza, `requires`).
Isto nije na gitu — predlozak je `configs/apps.example.yaml`. Pri ucitavanju se
provjerava da svaki `server` postoji u `servers.yaml` i da su `path` i
`panel_user` sigurni za shell.

### Env varijable

Sve staze imaju default relativan na working directory; env varijabla ga
mijenja (Docker, systemd, pokretanje iz drugog direktorija).

| Varijabla | Default | Sto je |
|---|---|---|
| `VPSCTL_CONFIG` | `configs/servers.yaml` | Put do config fajla |
| `VPSCTL_APPS` | `apps.yaml` pored `servers.yaml` | Put do apps configa |
| `VPSCTL_DATA` | `data` | Direktorij za SQLite bazu (`vpsctl.db`) |
| `VPSCTL_LOG_FILE` | `logs/vpsctl.log` | Log fajl. U `serve` modu bez ove varijable log ide na stdout |
| `VPSCTL_KNOWN_HOSTS` | `~/.ssh/known_hosts` | Provjera host kljuceva |
| `VPSCTL_LISTEN` | `127.0.0.1` | Adresa za `serve` (isto sto i `--listen`) |
| `VPSCTL_PORT` | `8080` | Port za `serve` (isto sto i `--port`) |
| `VPSCTL_API_TOKEN` | — | Token za API (vidi gore) |

---

## Autentikacija

1. SSH kljuc iz `key:` (samo kljuc bez passphrasea)
2. ssh-agent — Windows OpenSSH servis (`\\.\pipe\openssh-ssh-agent`) ili
   `SSH_AUTH_SOCK` na Linuxu. Kljuc s passphraseom ide ovuda: `ssh-add` jednom,
   a ako je `key:` zadan i postoji `key.pub`, taj kljuc se nudi prvi.
3. Password iz YAML-a
4. Interaktivni prompt ako nema nista od toga (ne u `serve` modu i ne kad se
   vrti vise servera paralelno)

Na Windowsu je agent servis po defaultu iskljucen. Jednom, kao administrator:

```powershell
Set-Service ssh-agent -StartupType Automatic; Start-Service ssh-agent
```

---

## Error handling

Poznate greske se prevode u jasne poruke:

| Greska sa servera | Prikazano |
|---|---|
| `Interactive authentication required` | nema sudo permisije |
| `Unit X not found` | servis ne postoji na serveru |
| `command not found` | komanda nije pronadjena |
| `permission denied` | permission denied |

Za sudo gresku — na serveru kao root:
```bash
echo "user ALL=(ALL) NOPASSWD: /bin/systemctl" >> /etc/sudoers.d/vpsctl
```

---

## Logging i history

- `logs/vpsctl.log` — plain text log svake operacije (`serve`: stdout)
- `data/vpsctl.db` — SQLite, trajanje, source (cli/api)

```bash
vpsctl history mellon --limit 20
```

---

## Struktura projekta

```
vpsctl/
├── cmd/
│   ├── root.go, version.go, list.go
│   ├── ping.go, exec.go, update.go
│   ├── restart.go, history.go, serve.go
│   ├── trust.go, certs.go, inventory.go
├── internal/
│   ├── config/config.go
│   ├── ssh/ssh.go + hostkeys.go
│   ├── ops/ops.go          (SSH + history + log, dijele ga CLI i API)
│   ├── host/               (Host interface, SSH implementacija, Fake za testove)
│   ├── facts/              (OS, panel, PHP verzije — read-only inventory)
│   ├── certs/certs.go      (provjera TLS certifikata)
│   ├── output/output.go
│   ├── logger/logger.go
│   ├── store/store.go + job.go
│   ├── api/api.go + auth.go
│   └── web/
│       ├── web.go
│       └── static/ (index.html, style.css, app.js)
├── configs/
│   ├── servers.yaml, apps.yaml (nisu na gitu)
│   └── servers.example.yaml, apps.example.yaml
├── data/    (nije na gitu)
├── logs/    (nije na gitu)
└── main.go
```

---

## Roadmap

- [x] Cobra CLI setup
- [x] YAML config
- [x] SSH exec + parallel
- [x] Password + key + interaktivna auth
- [x] TCP ping s latencijom
- [x] Colored output
- [x] Logging u fajl
- [x] SSH timeout
- [x] vpsctl update
- [x] vpsctl restart
- [x] REST API (Gin)
- [x] SQLite job history
- [x] Web GUI (embed)
- [x] Error handling (SilenceUsage, friendlyError)
- [x] known_hosts provjera + vpsctl trust
- [x] vpsctl certs
- [x] API token, env staze, graceful shutdown
- [x] vpsctl inventory (OS, panel, PHP)
- [x] apps.yaml + ucitavanje i validacija
- [ ] Detect komponenti, doctor, stack check
- [ ] Docker deploy
- [ ] vpsctl ssh — interaktivni shell