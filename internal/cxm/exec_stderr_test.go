package cxm

import (
	"bytes"
	"strings"
	"testing"
)

func TestExecLoginDiagnostic(t *testing.T) {
	const hint = "cxm login work"
	other := strings.Repeat("a", 70000) + codexLoginError + "\n"
	for _, tc := range []struct{ input, want string }{
		{codexLoginError, hint},
		{codexLoginError + "\r\n", hint + "\r\n"},
		{"warning\n" + codexLoginError + "\nmore", "warning\n" + hint + "\nmore"},
		{"log: " + codexLoginError, "log: " + codexLoginError},
		{codexLoginError + " extra\n", codexLoginError + " extra\n"},
		{"Error: Not logged in.", "Error: Not logged in."},
		{"Error: Not logged in.\n", "Error: Not logged in.\n"},
		{other, other},
	} {
		for _, size := range []int{1, 11, len(tc.input)} {
			var out bytes.Buffer
			w := execStderr{out: &out, hint: hint}
			for data := []byte(tc.input); len(data) > 0; {
				n := min(size, len(data))
				if written, err := w.Write(data[:n]); written != n || err != nil {
					t.Fatalf("wrote %d of %d bytes: %v", written, n, err)
				}
				data = data[n:]
			}
			if err := w.flush(); err != nil || out.String() != tc.want {
				t.Fatalf("chunk size %d: got %.120q, want %.120q, err %v", size, out.String(), tc.want, err)
			}
		}
	}
}

func TestLoginHintUsesSelectedHome(t *testing.T) {
	t.Setenv("CXM_DEV_HOME", "/example project/.dev")
	dev := Store{Root: "/example project/.dev"}
	hint := dev.loginHint("work")
	if !strings.Contains(hint, "./dev.sh login work") || !strings.Contains(hint, "cxm login work --home '/example project/.dev'") {
		t.Fatal(hint)
	}
	other := Store{Root: "/other"}
	if got := other.loginHint("test"); strings.Contains(got, "./dev.sh") || !strings.Contains(got, "login test --home /other") {
		t.Fatal(got)
	}
}
