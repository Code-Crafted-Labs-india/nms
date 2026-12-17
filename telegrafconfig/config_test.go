package telegrafconfig

import (
	"strings"
	"testing"
)

func TestRenderIncludesIdentityAndCiscoResourcePolling(t *testing.T) {
	config := render([]target{{
		address:   "192.168.10.10",
		version:   "v2c",
		community: "public",
	}})

	for _, required := range []string{
		"1.3.6.1.2.1.1.1.0",
		"1.3.6.1.4.1.9.9.109.1.1.1.1.5",
		"1.3.6.1.4.1.9.9.48.1.1.1.5",
		"1.3.6.1.4.1.9.9.48.1.1.1.6",
	} {
		if !strings.Contains(config, required) {
			t.Fatalf("rendered Telegraf config missing OID %s", required)
		}
	}
}
