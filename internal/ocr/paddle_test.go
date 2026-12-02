package ocr

import (
	"os/exec"
	"strings"
	"testing"
)

// A PaddleOCR line becomes words at their place along it, so "DB_PASSWORD=..." rows and
// "api key: value" rows are found as with tesseract.
func TestSplitLineAndParse(t *testing.T) {
	w := SplitLine("API_KEY sk-proj-AbC123", 100, 10, 320, 30, 92)
	if len(w) != 2 || w[0].Text != "API_KEY" || w[0].X0 != 100 || w[1].Text != "sk-proj-AbC123" || w[1].X1 != 320 {
		t.Fatalf("%+v", w)
	}
	if w[0].X1 >= w[1].X0 {
		t.Fatalf("words overlap: %+v", w)
	}
	words, err := parsePaddle(`[[10, 20, 210, 40, "Owner: jane.doe@example.com", 0.93]]` + "\n")
	if err != nil || len(words) != 2 || words[1].Text != "jane.doe@example.com" || words[1].Conf != 93 {
		t.Fatalf("%+v %v", words, err)
	}
	rows := BuildRows(words, 0, 0)
	if len(rows) != 1 || !strings.Contains(rows[0].Text, "jane.doe@example.com") {
		t.Fatalf("%+v", rows)
	}
	if _, err := parsePaddle("Traceback (most recent call last)"); err == nil {
		t.Fatal("a crash read as no text")
	}
}

// The helper protocol, with a fake helper: a size line, the pixels, one JSON line back.
func TestPaddleProtocol(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh")
	}
	p, err := StartPaddle(2, func() (*exec.Cmd, error) {
		return exec.Command("sh", "-c", `while read w h; do head -c $((w*h)) >/dev/null; echo '[[0, 0, 40, 10, "hello world", 0.9]]'; done`), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	for i := 0; i < 3; i++ {
		w, err := p.Gray(make([]byte, 8*4), 8, 4)
		if err != nil || len(w) != 2 || w[1].Text != "world" {
			t.Fatalf("%+v %v", w, err)
		}
	}
}
