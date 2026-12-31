package catalog

import "testing"

func TestBuiltIn(t *testing.T) {
	items, err := Load()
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
