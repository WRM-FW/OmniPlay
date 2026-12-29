package app

import (
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"github.com/egoist/mygo/ui"
)

// saveShot writes what tt shows to $MYDOUYIN_SHOTS/name.png, to look at.
func saveShot(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	dir := os.Getenv("MYDOUYIN_SHOTS")
	if dir == "" {
		return
	}
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}

func TestEdgeDockOffSettingPersists(t *testing.T) {
	t.Parallel()
	first := settingsApp(t, `{}`)
	if first.dockOff {
		t.Fatal("off on a first launch")
	}
	if b, err := json.Marshal(first.current()); err != nil || strings.Contains(string(b), "edgeDockOff") {
		t.Fatalf("a first launch saves %s, %v", b, err)
	}
	a := settingsApp(t, `{"edgeDockOff":true}`)
	if !a.dockOff || !a.current().EdgeDockOff {
		t.Fatalf("read back %v, saved %v", a.dockOff, a.current().EdgeDockOff)
	}
}

