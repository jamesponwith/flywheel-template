// Tests for post-edit.sh, the PostToolUse hook. A Go test around a shell
// script so the refusals run under `go test -short ./...` on every commit.
package flywheel

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestPostEdit(t *testing.T) {
	script, err := filepath.Abs("post-edit.sh")
	if err != nil {
		t.Fatal(err)
	}
	mod := t.TempDir()
	write := func(name, body string) string {
		p := filepath.Join(mod, name)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	write("go.mod", "module example.com/m\n\ngo 1.22\n")
	clean := write("clean.go", "package m\n\nfunc Add(a, b int) int { return a + b }\n")
	ugly := write("ugly.go", "package m\nfunc  Sub(a,b int) int {return a-b}\n")
	notes := write("notes.md", "not go\n")
	os.Mkdir(filepath.Join(mod, "tools"), 0o755)
	tagged := write("tools/tools.go", "//go:build tools\n\npackage tools\n")
	outside := filepath.Join(t.TempDir(), "x.go")
	os.WriteFile(outside, []byte("package  x\n"), 0o644)

	tests := []struct {
		name  string
		input string
		code  int
	}{
		{"clean file passes", `{"tool_input":{"file_path":"` + clean + `"}}`, 0},
		{"unformatted file goes back to the agent", `{"tool_input":{"file_path":"` + ugly + `"}}`, 2},
		{"non-Go file is ignored", `{"tool_input":{"file_path":"` + notes + `"}}`, 0},
		{"deleted file is ignored", `{"tool_input":{"file_path":"` + mod + `/gone.go"}}`, 0},
		{"no file_path is ignored", `{"tool_input":{"command":"ls"}}`, 0},
		{"file outside the project is ignored", `{"tool_input":{"file_path":"` + outside + `"}}`, 0},
		{"all-build-tagged directory is not a vet failure", `{"tool_input":{"file_path":"` + tagged + `"}}`, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := exec.Command("bash", script)
			c.Env = append(os.Environ(), "CLAUDE_PROJECT_DIR="+mod)
			c.Stdin = strings.NewReader(tt.input)
			out, _ := c.CombinedOutput()
			if got := c.ProcessState.ExitCode(); got != tt.code {
				t.Fatalf("exit %d, want %d: %s", got, tt.code, out)
			}
		})
	}

	// A vet failure in the edited package also goes back to the agent.
	os.Remove(ugly)
	write("bad.go", "package m\n\nimport \"fmt\"\n\nfunc P() { fmt.Printf(\"%d\\n\", \"s\") }\n")
	c := exec.Command("bash", script)
	c.Env = append(os.Environ(), "CLAUDE_PROJECT_DIR="+mod)
	c.Stdin = strings.NewReader(`{"tool_input":{"file_path":"` + filepath.Join(mod, "bad.go") + `"}}`)
	out, _ := c.CombinedOutput()
	if c.ProcessState.ExitCode() != 2 || !strings.Contains(string(out), "go vet") {
		t.Fatalf("vet failure: exit %d: %s", c.ProcessState.ExitCode(), out)
	}
}
