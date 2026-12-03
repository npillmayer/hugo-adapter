package hugo

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func p0(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "doc", "qualification", "p0", "raw", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}
func TestQualifiedProbeDecoders(t *testing.T) {
	v, err := DecodeConfig(p0(t, "config-base.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(v.EnabledLanguages, []string{"en"}) || !reflect.DeepEqual(v.Outputs["home"], []string{"html", "rss", "markdown", "llms"}) {
		t.Fatalf("unexpected view: %+v", v)
	}
	custom, err := DecodeConfig(p0(t, "config-custom-mounts.json"))
	if err != nil {
		t.Fatal(err)
	}
	var files []string
	if err := json.Unmarshal(custom.ProjectMounts[1]["files"], &files); err != nil || !reflect.DeepEqual(files, []string{"keep.txt"}) {
		t.Fatalf("files lost: %s", custom.ProjectMounts[1]["files"])
	}
	if string(custom.ProjectMounts[0]["disablewatch"]) != "true" || string(custom.ProjectMounts[0]["files"]) != "null" {
		t.Fatal("zero/null mount options lost")
	}
	groups, err := DecodeMounts(p0(t, "mounts-base.jsonstream"))
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) != 2 || groups[0].Path != "project" || groups[1].Owner != "project" || len(groups[0].Mounts) != 7 {
		t.Fatalf("wrong mount grouping: %+v", groups)
	}
	if _, ok := groups[0].Mounts[0]["files"]; ok {
		t.Fatal("invented missing mount option")
	}
	v.Raw["newfield"] = json.RawMessage(`{"nothing":null,"zero":0,"big":9007199254740993,"ordered":[3,1,2],"params":{"MixedCase":false}}`)
	b, _ := json.Marshal(v.Raw)
	again, err := DecodeConfig(b)
	if err != nil {
		t.Fatal(err)
	}
	if string(again.Raw["newfield"]) != string(v.Raw["newfield"]) {
		t.Fatal("unknown evidence changed")
	}
}
func TestRejectUnsupportedProbeShapes(t *testing.T) {
	for _, data := range []string{`[]`, `{}`, `{"x":1,"x":2}`, `{"x":{"y":1,"y":2}}`, `{"x":null} trailing`, `null`} {
		if _, err := DecodeConfig([]byte(data)); err == nil {
			t.Errorf("accepted config %s", data)
		}
	}
	base := string(p0(t, "mounts-base.jsonstream"))
	for _, data := range []string{"", `[]`, `{"path":"project"}`, base + "garbage", base + base, strings.Replace(base, `"mounts": [`, `"mounts": null, "extra": [`, 1)} {
		if _, err := DecodeMounts([]byte(data)); err == nil {
			t.Errorf("accepted bad mount stream %.80s", data)
		}
	}
}
