package catalog

import "testing"

func TestBuiltIn(t *testing.T) {
	items, err := Load("windows", "amd64")
	if err != nil {
		t.Fatal(err)
	}
	guest := 0
	for _, it := range items {
		if it.Access == Guest {
			guest++
		}
	}
	if guest == 0 {
		t.Fatal("nothing for guests")
	}
}

func TestRefused(t *testing.T) {
	for name, s := range map[string]string{
		"path in id":      `[{"id":"../x","name":"x","licence":"l","exe":"x.exe","access":"guest","source":"github","repo":"a/b","asset":"*"}]`,
		"path in exe":     `[{"id":"x","name":"x","licence":"l","exe":"../x.exe","access":"guest","source":"github","repo":"a/b","asset":"*"}]`,
		"path in folder":  `[{"id":"x","name":"x","licence":"l","community":"../x","access":"guest","source":"github","repo":"a/b","asset":"*"}]`,
		"page elsewhere":  `[{"id":"x","name":"x","licence":"l","exe":"x.exe","page":"http://example.com/","access":"guest","source":"github","repo":"a/b","asset":"*"}]`,
		"no licence":      `[{"id":"x","name":"x","exe":"x.exe","access":"guest","source":"github","repo":"a/b","asset":"*"}]`,
		"guest on MyCrew": `[{"id":"x","name":"x","licence":"l","exe":"x.exe","access":"guest","source":"mycrew"}]`,
	} {
		if _, err := parse([]byte(s)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestOnAMac(t *testing.T) {
	items, err := Load("darwin", "arm64")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].ID != "simconnect-mcp" || items[0].Asset != "simconnect-mcp_*_darwin_arm64.tar.gz" || items[0].Exe != "simconnect-mcp" || items[0].MCP.Env["MCP_MODE"] != "docs" || items[0].Repo == "" {
		t.Fatalf("%+v", items)
	}
}
