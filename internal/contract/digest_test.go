package contract

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestByteDigestAndLegacyIdentities(t *testing.T) {
	const expected = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
	b := []byte("abc")
	if got := DigestBytes(b); string(got) != expected {
		t.Fatal(got)
	}
	stream, err := DigestReader(strings.NewReader("abc"))
	if err != nil || string(stream) != expected {
		t.Fatal(stream, err)
	}
	if string(DigestBytes(b)) == strings.TrimPrefix(string(FileHash(b)), "file-") {
		t.Fatal("legacy domain hash reinterpreted as byte digest")
	}
	legacy, _ := FileHashReader(strings.NewReader("abc"))
	if legacy != FileHash(b) {
		t.Fatal("legacy identity changed")
	}
	for _, bad := range []ContentDigest{"", ContentDigest("file-" + expected), ContentDigest(strings.ToUpper(expected))} {
		if bad.Valid() {
			t.Fatal("invalid digest accepted", bad)
		}
	}
	id, _ := NewRecipeID(map[string]string{"sha256": expected})
	if !id.Valid() || string(id) == expected {
		t.Fatal("recipe and file domains conflated")
	}
}
func TestPreparedProjectExactConsumerContract(t *testing.T) {
	files := map[string][]byte{"document.html": []byte("<p>Text</p>"), "fonts.yaml": []byte("default: fonts/body.ttf"), "fonts/body.ttf": []byte("fixture bytes"), "manifest.json": []byte("{}")}
	inv, _ := Inventory(files)
	p := PreparedProject{1, "generation-fixture", "document.html", []string{}, "manifest.json", "fonts.yaml", inv}
	if err := p.Validate(files); err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	var q PreparedProject
	if err = DecodeStrict(b, &q); err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	_ = json.Unmarshal(b, &fields)
	if len(fields) != 7 {
		t.Fatal("consumer descriptor shape changed", string(b))
	}
	fields["digest_scheme"], _ = json.Marshal(FileDigestScheme)
	bad, _ := json.Marshal(fields)
	if DecodeStrict(bad, &q) == nil {
		t.Fatal("injected consumer field accepted")
	}
	files["fonts/body.ttf"][0] = 'X'
	if p.Validate(files) == nil {
		t.Fatal("changed captured bytes accepted")
	}
}
