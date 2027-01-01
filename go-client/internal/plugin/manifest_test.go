package plugin

import (
	"os"
	"slices"
	"strings"
	"testing"
)

const header = `{"api":1,"id":"studio.test","version":"1.9.0","name":"Studio","author":"Example","summary":"demo","tiles":[`

func TestTemplateContract(t *testing.T) {
	for _, spec := range []struct {
		tile, permission string
	}{
		{`"type":"clock","utcOffset":-720`, "desktop"},
		{`"type":"clock","utcOffset":840`, "desktop"},
		{`"type":"countdown","date":"2028-02-29"`, "desktop"},
		{`"type":"calendar"`, "desktop"},
		{`"type":"pinned"`, "shortcuts"},
		{`"type":"recent"`, "shortcuts"},
		{`"type":"folders"`, "files"},
		{`"type":"files","extensions":["7z","pdf"]`, "files"},
	} {
		raw := []byte(header + `{"id":"one","title":"test",` + spec.tile + `}]}`)
		m, err := Parse(raw)
		if err != nil || !slices.Contains(m.Info(raw).Permissions, spec.permission) || m.Key(m.Tiles[0]) != "studio.test:one" {
			t.Fatalf("%s: %v", spec.tile, err)
		}
	}
}

func TestRejectAmbiguousAndUnsupportedDeclarations(t *testing.T) {
	for _, bad := range []string{
		`"type":"calendar","extensions":[]`,
		`"type":"clock","utcOffset":841`,
		`"type":"clock","utcOffset":null`,
		`"type":"clock","utcoffset":5`,
		`"type":"calendar","type":"pinned"`,
		`"type":"calendar","Type":"recent"`,
		`"type":"weather"`,
		`"type":"bluetooth"`,
		`"type":"files","extensions":["pdf","pdf"]`,
		`"type":"files","extensions":[".png"]`,
		`"type":"calendar","url":"https://example.org/"`,
	} {
		raw := []byte(header + `{"id":"one","title":"test",` + bad + `}]}`)
		if _, err := Parse(raw); err == nil {
			t.Fatalf("accepted %s", bad)
		}
	}
	for _, id := range []string{"aux.test", "con.reader", "com9.name", "lpt1.demo", "studio..dev", "reader.1", "studio/name"} {
		if ValidID(id) {
			t.Errorf("accepted %q", id)
		}
	}
}

func TestPluginGuideIsImportable(t *testing.T) {
	raw, err := os.ReadFile("../../plugins/README.md")
	if err != nil {
		t.Fatal(err)
	}
	_, body, found := strings.Cut(string(raw), "```json")
	example, _, closed := strings.Cut(body, "```")
	if !found || !closed {
		t.Fatal("example missing from guide")
	}
	if _, err := Parse([]byte(example)); err != nil {
		t.Fatal(err)
	}
}
