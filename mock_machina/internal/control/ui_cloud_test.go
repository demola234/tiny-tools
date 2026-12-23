package control_test

import (
	"strings"
	"testing"
)

// The dashboard is the local half of the mockup. Its cloud half (accounts,
// teams, deploys, billing) needs a server the binary doesn't have, so none
// of it may creep into the local pages.
func TestUI_NoCloudOnlyElements(t *testing.T) {
	t.Parallel()

	f := newFixtureWith(t, "", map[string]string{"routes/users.yaml": uiRoutesYAML, "routes/cart.yaml": cartYAML})
	for _, target := range []string{"/__mockmachina/ui/", "/__mockmachina/ui/routes/users.list", "/__mockmachina/ui/traffic", "/__mockmachina/ui/data", "/__mockmachina/ui/scenarios", "/__mockmachina/ui/coverage", "/__mockmachina/ui/settings"} {
		body := f.raw(t, "GET", target, "", nil).Body.String()
		for _, word := range []string{"Invite", "Deploy", "Billing", "staging", "Sign out", "Environments", "Notifications"} {
			if strings.Contains(body, word) {
				t.Errorf("%s mentions %q, a cloud-only feature", target, word)
			}
		}
	}
}
