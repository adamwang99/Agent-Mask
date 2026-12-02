package toast

import (
	"encoding/base64"
	"strings"
	"testing"
)

// The script reaches PowerShell intact as UTF-16LE, and every value goes in by environment
// (nothing the user named is ever pasted into the code).
func TestEncodeAndNoValuesInScript(t *testing.T) {
	b, err := base64.StdEncoding.DecodeString(Encode("Ăn é"))
	if err != nil || len(b) != 8 || b[0] != 0x02 || b[1] != 0x01 {
		t.Fatalf("%v % x", err, b)
	}
	for _, v := range []string{"$env:T_ID", "$env:T_TITLE", "$env:T_TEXT", "$env:T_FOLDER", "SecurityElement]::Escape"} {
		if !strings.Contains(script, v) {
			t.Errorf("script lacks %s", v)
		}
	}
	if err := Show(App{ID: "X"}, Notice{}); err == nil && !isWindows() {
		t.Fatal("Show off Windows must fail so the caller falls back")
	}
}
