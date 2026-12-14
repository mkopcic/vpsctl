package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/spf13/cobra"

	"github.com/mkopcic/vpsctl/internal/config"
	"github.com/mkopcic/vpsctl/internal/facts"
	"github.com/mkopcic/vpsctl/internal/host"
	"github.com/mkopcic/vpsctl/internal/ops"
	"github.com/mkopcic/vpsctl/internal/output"
)

var inventoryCmd = &cobra.Command{
	Use:   "inventory [server|all]",
	Short: "Show OS, panel and PHP versions (read-only)",
	Long: `Skupi osnovne cinjenice o serveru: OS i obitelj (debian/rhel), hosting
panel (virtualmin/cwp/none) i sve instalirane PHP verzije.

Samo cita — nijedna komanda ne mijenja server. Bez argumenta vrti sve servere.`,
	Args:         cobra.MaximumNArgs(1),
	SilenceUsage: true,

	RunE: func(cmd *cobra.Command, args []string) error {
		target := "all"
		if len(args) == 1 {
			target = args[0]
		}
		timeout, _ := cmd.Flags().GetDuration("timeout")
		asJSON, _ := cmd.Flags().GetBool("json")

		cfg, err := config.Load()
		if err != nil {
			return err
		}
		servers, err := ops.Targets(cfg, target)
		if err != nil {
			return err
		}

		ctx, cancel := context.WithTimeout(cmd.Context(), timeout)
		defer cancel()

		// Paralelno po serverima, ali rezultati na istom indexu kao u
		// servers.yaml — ispis je uvijek istim redom.
		//
		// Vise servera paralelno = vise password promptova u isto vrijeme na
		// istom terminalu. Tada bez prompta; server bez kljuca/passworda u
		// YAML-u padne s jasnom porukom, a moze se vrtjeti zasebno.
		noPrompt := len(servers) > 1

		results := make([]inventoryResult, len(servers))
		var wg sync.WaitGroup
		for i, server := range servers {
			wg.Go(func() {
				results[i] = gatherServer(ctx, server, noPrompt)
			})
		}
		wg.Wait()

		if asJSON {
			return printInventoryJSON(os.Stdout, results)
		}

		failed := 0
		for _, r := range results {
			if r.Err != nil {
				failed++
			}
			printInventory(r)
		}
		if failed > 0 {
			return fmt.Errorf("%d od %d servera nije odgovorilo", failed, len(results))
		}
		return nil
	},
}

type inventoryResult struct {
	Server string
	Facts  facts.Facts
	Err    error
}

func gatherServer(ctx context.Context, server config.Server, noPrompt bool) inventoryResult {
	res := inventoryResult{Server: server.Name}

	sshCfg := ops.SSHConfig(server)
	sshCfg.NoPrompt = noPrompt

	h, err := host.Dial(ctx, server.Name, sshCfg)
	if err != nil {
		res.Err = err
		return res
	}
	defer h.Close()

	res.Facts, res.Err = facts.Gather(ctx, h)
	return res
}

func printInventory(r inventoryResult) {
	if r.Err != nil {
		msg := friendlyError("", r.Err.Error())
		if strings.Contains(msg, "unable to authenticate") {
			msg = "auth nije uspio (key, ssh-agent, password) — provjeri `ssh-add -l` ili pokreni zasebno: vpsctl inventory " + r.Server
		}
		output.Fail("%s — %s", r.Server, msg)
		return
	}

	f := r.Facts
	output.OK("%s", r.Server)

	osName := f.OS.PrettyName
	if osName == "" {
		osName = "nepoznat (nema /etc/os-release)"
	}
	fmt.Printf("       OS     %s [%s]\n", osName, f.OS.Family)
	fmt.Printf("       Panel  %s\n", f.Panel)

	if len(f.PHP) == 0 {
		fmt.Printf("       PHP    -\n")
		return
	}
	for i, p := range f.PHP {
		label := "PHP"
		if i > 0 {
			label = ""
		}
		def := ""
		if p.Default {
			def = "  (default php)"
		}
		fmt.Printf("       %-6s %-8s %s%s\n", label, p.Version, strings.Join(p.Paths, ", "), def)
	}
}

// inventoryJSON je oblik za --json. Error ide kao string — error tip se
// u JSON-u serijalizira kao {}.
type inventoryJSON struct {
	Server string       `json:"server"`
	Facts  *facts.Facts `json:"facts,omitempty"`
	Error  string       `json:"error,omitempty"`
}

func printInventoryJSON(w io.Writer, results []inventoryResult) error {
	out := make([]inventoryJSON, len(results))
	for i, r := range results {
		out[i].Server = r.Server
		if r.Err != nil {
			out[i].Error = r.Err.Error()
		} else {
			out[i].Facts = &r.Facts
		}
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}

func init() {
	inventoryCmd.Flags().Duration("timeout", 30*time.Second, "Max trajanje za sve servere zajedno")
	inventoryCmd.Flags().Bool("json", false, "Ispis kao JSON")
	rootCmd.AddCommand(inventoryCmd)
}
