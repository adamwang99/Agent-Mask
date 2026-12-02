package ocr

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"sync"
	"unicode/utf8"
)

// Paddle reads text with PaddleOCR's PP-OCR models (the "ocr" pack: RapidOCR on ONNX Runtime),
// next to or instead of tesseract. On screen recordings it keeps reading small, blurred and
// light-on-dark text where tesseract loses lines; tesseract is faster and sharper on clean
// text, so the two together miss least. A few helper processes stay up for a whole scan (the
// models load once); each frame goes to a free one.
type Paddle struct {
	free chan *paddleProc
	all  []*paddleProc
}

type paddleProc struct {
	cmd *exec.Cmd
	in  io.WriteCloser
	out *bufio.Reader
}

// StartPaddle starts n helpers; cmd makes one (packs.Command("ocr", "serve")).
func StartPaddle(n int, cmd func() (*exec.Cmd, error)) (*Paddle, error) {
	p := &Paddle{free: make(chan *paddleProc, n)}
	for i := 0; i < n; i++ {
		c, err := cmd()
		if err != nil {
			p.Close()
			return nil, err
		}
		in, err := c.StdinPipe()
		if err != nil {
			p.Close()
			return nil, err
		}
		out, err := c.StdoutPipe()
		if err != nil {
			p.Close()
			return nil, err
		}
		if err := c.Start(); err != nil {
			p.Close()
			return nil, fmt.Errorf("PaddleOCR: %w", err)
		}
		pp := &paddleProc{cmd: c, in: in, out: bufio.NewReaderSize(out, 1<<16)}
		p.all = append(p.all, pp)
		p.free <- pp
	}
	return p, nil
}

// Gray reads one 8-bit gray frame. Each text line PaddleOCR finds is split into words, placed
// along the line by their share of its characters, so the rows and detectors built for
// tesseract's words work unchanged.
func (p *Paddle) Gray(gray []byte, w, h int) ([]Word, error) {
	pp := <-p.free
	defer func() { p.free <- pp }()
	if _, err := fmt.Fprintf(pp.in, "%d %d\n", w, h); err != nil {
		return nil, fmt.Errorf("PaddleOCR stopped: %w", err)
	}
	if _, err := pp.in.Write(gray); err != nil {
		return nil, fmt.Errorf("PaddleOCR stopped: %w", err)
	}
	line, err := pp.out.ReadString('\n')
	if err != nil {
		return nil, fmt.Errorf("PaddleOCR stopped: %w", err)
	}
	return parsePaddle(line)
}

func parsePaddle(line string) ([]Word, error) {
	var rows [][]any
	if err := json.Unmarshal([]byte(line), &rows); err != nil {
		return nil, fmt.Errorf("PaddleOCR answered %q: %w", strings.TrimSpace(line), err)
	}
	var words []Word
	for _, r := range rows {
		if len(r) < 6 {
			continue
		}
		f := func(i int) float64 { v, _ := r[i].(float64); return v }
		text, _ := r[4].(string)
		words = append(words, SplitLine(text, f(0), f(1), f(2), f(3), 100*f(5))...)
	}
	return words, nil
}

// SplitLine turns one line box into word boxes, each as wide as its share of the characters
// (spaces count, so the gaps fall where they are).
func SplitLine(text string, x0, y0, x1, y1, conf float64) []Word {
	total := utf8.RuneCountInString(text)
	if total == 0 || x1 <= x0 {
		return nil
	}
	per := (x1 - x0) / float64(total)
	var out []Word
	pos := 0
	for _, f := range strings.Split(text, " ") {
		n := utf8.RuneCountInString(f)
		if n > 0 {
			out = append(out, Word{Text: f, X0: x0 + float64(pos)*per, Y0: y0, X1: x0 + float64(pos+n)*per, Y1: y1, Conf: conf})
		}
		pos += n + 1
	}
	return out
}

// Close stops the helpers.
func (p *Paddle) Close() {
	var wg sync.WaitGroup
	for _, pp := range p.all {
		wg.Add(1)
		go func(pp *paddleProc) {
			defer wg.Done()
			pp.in.Close()
			_ = pp.cmd.Wait()
		}(pp)
	}
	wg.Wait()
}
