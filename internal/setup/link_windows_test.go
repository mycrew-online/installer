package setup

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"unicode/utf16"
)

func TestLinkTakesAnyName(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Дмитрий 東京 & %A%")
	os.MkdirAll(dir, 0o755)
	target, link := filepath.Join(dir, "x.exe"), filepath.Join(dir, "x.lnk")
	os.WriteFile(target, nil, 0o644)
	if err := makeLink(link, target, dir, "Имя"); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(link)
	if err != nil {
		t.Fatal(err)
	}
	var want []byte
	for _, u := range utf16.Encode([]rune("Дмитрий 東京")) {
		want = append(want, byte(u), byte(u>>8))
	}
	if !bytes.Contains(b, want) {
		t.Fatal("the shortcut does not have the name")
	}
}
