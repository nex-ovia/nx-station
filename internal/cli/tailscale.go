package cli

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/nex-ovia/nx-station/internal/host"
)

type tailnetSelf struct{ dns, login string }

// tailscaleSelf reads this machine's tailnet name and owner.
func tailscaleSelf(run host.Exec) (tailnetSelf, error) {
	out, err := run("tailscale", "status", "--json")
	if err != nil {
		return tailnetSelf{}, fmt.Errorf("tailscale status: %w: %s", err, out)
	}
	var st struct {
		Self struct {
			DNSName string
			UserID  int64
		}
		User map[string]struct{ LoginName string }
	}
	// Warnings can precede the JSON.
	if i := strings.IndexByte(out, '{'); i > 0 {
		out = out[i:]
	}
	if err := json.Unmarshal([]byte(out), &st); err != nil {
		return tailnetSelf{}, fmt.Errorf("tailscale status: %w", err)
	}
	self := tailnetSelf{dns: strings.TrimSuffix(st.Self.DNSName, "."), login: st.User[strconv.FormatInt(st.Self.UserID, 10)].LoginName}
	if self.dns == "" || self.login == "" {
		return tailnetSelf{}, fmt.Errorf("tailscale status: no name or login; is Tailscale signed in?")
	}
	return self, nil
}
