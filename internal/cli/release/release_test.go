package release

import "testing"

func TestCommands(t *testing.T) {
	group := Command()
	for _, name := range []string{"candidate", "prepare", "development", "promote"} {
		c, _, err := group.Find([]string{name})
		if err != nil || c.Name() != name {
			t.Fatalf("missing command %s", name)
		}
		flag := "version"
		if name == "promote" {
			flag = "from"
		}
		for _, f := range []string{"json", "field", flag} {
			if c.Flags().Lookup(f) == nil {
				t.Errorf("%s missing --%s", name, f)
			}
		}
	}
}
