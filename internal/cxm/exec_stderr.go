package cxm

import (
	"bytes"
	"io"
)

const codexLoginError = "Error: Not logged in. Run `codex login` or set CODEX_API_KEY."

// Only hold bytes that could still be the exact Codex login diagnostic.
// Other output, including prompts without a newline, streams immediately.
type execStderr struct {
	out     io.Writer
	hint    string
	pending []byte
	midLine bool
}

func (w *execStderr) Write(p []byte) (int, error) {
	written := 0
	for len(p) > 0 {
		line, rest, newline := bytes.Cut(p, []byte{'\n'})
		chunk := p[:len(p)-len(rest)]
		if !w.midLine && len(w.pending)+len(line) <= len(codexLoginError)+1 {
			w.pending = append(w.pending, line...)
			if newline {
				w.pending = append(w.pending, '\n')
			}
			if newline || !bytes.HasPrefix([]byte(codexLoginError+"\r"), w.pending) {
				if err := w.flush(); err != nil {
					return written, err
				}
				w.midLine = !newline
			}
		} else {
			if _, err := w.out.Write(w.pending); err != nil {
				return written, err
			}
			w.pending = w.pending[:0]
			if _, err := w.out.Write(chunk); err != nil {
				return written, err
			}
			w.midLine = !newline
		}
		written += len(chunk)
		p = rest
	}
	return written, nil
}

func (w *execStderr) flush() error {
	line := bytes.TrimSuffix(bytes.TrimSuffix(w.pending, []byte{'\n'}), []byte{'\r'})
	var err error
	if string(line) == codexLoginError {
		_, err = io.WriteString(w.out, w.hint+string(w.pending[len(line):]))
	} else if len(w.pending) > 0 {
		_, err = w.out.Write(w.pending)
	}
	w.pending = w.pending[:0]
	return err
}
