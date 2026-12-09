package process

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInvocationIdentityAndPrivacy(t *testing.T) {
	root := t.TempDir()
	exe := filepath.Join(root, "tool with spaces")
	if err := os.WriteFile(exe, []byte("tool bytes"), 0700); err != nil {
		t.Fatal(err)
	}
	c := Command{Executable: exe, Dir: root, Args: []string{"secret-argument", "$(not-a-shell)"}, Env: []string{"TOKEN=private-value", "A=1"}}
	a, err := Capture(c)
	if err != nil {
		t.Fatal(err)
	}
	c.Env = []string{"A=1", "TOKEN=private-value"}
	b, err := Capture(c)
	if err != nil || a.Identity != b.Identity {
		t.Fatal("environment order changed identity")
	}
	for _, v := range []any{a, c, Result(ProcessSummary{Status: "failed"}, []byte("secret-argument"), []byte("private-value"), "private-value")} {
		data, _ := json.Marshal(v)
		for _, secret := range []string{"secret-argument", "private-value"} {
			if strings.Contains(string(data), secret) || strings.Contains(fmt.Sprintf("%#v", v), secret) {
				t.Fatal("private invocation data leaked")
			}
		}
	}
	c.Args[0] = "changed"
	b, err = Capture(c)
	if err != nil || a.Identity == b.Identity {
		t.Fatal("arguments not bound")
	}
	if err = os.WriteFile(exe, []byte("new tool"), 0700); err != nil {
		t.Fatal(err)
	}
	d, err := Capture(c)
	if err != nil || d.Tool.SHA256 == b.Tool.SHA256 || d.Identity == b.Identity {
		t.Fatal("tool bytes not bound")
	}
}
