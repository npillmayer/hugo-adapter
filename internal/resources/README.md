# Capturing publication resources

Use a canonical HTTP(S) `BaseURL` ending in `/` and a reader for one publication.
URLs are mapped to relative physical paths under that base; resource capture does
not fetch the network or search original source directories.

## Capture a stylesheet closure

```go
package example

import "github.com/npillmayer/hugo-adapter/internal/resources"

func styles() (resources.Capture, error) {
    mapping := resources.Mapping{BaseURL: "https://example.test/manual/"}
    files := map[string][]byte{
        "styles/main.css": []byte(`@import "more.css"; body { color: black; }`),
        "styles/more.css": []byte(`p { margin: 0; }`),
    }
    return resources.Collect(mapping, resources.MemoryReader(files), []resources.Reference{
        {From: "https://example.test/manual/_tyse/document.html", URL: "../styles/main.css", Kind: "css"},
    })
}
```

`Collect` follows supported imports/URLs, including conditional branches, and
bounds cycles, byte totals and graph size. It returns captured bytes and an
inventory of originating references. Container checks are not a promise that a
resource is admitted by the typesetter profile.

Use `DiskReader(*os.Root)` for generated files: it rejects symlink components,
bounds each file to `MaxFile` and checks for changes during capture. Close the
root after use. `MemoryReader` copies bytes from an existing map; it does not
apply disk-reader limits, and callers must not mutate that map concurrently.

`Mapping.Resolve` rejects external origins, paths escaping the base, queries,
fragments and ambiguous encodings. `Mapping.URL` converts a physical relative
path to its website URL. Hyperlinks are distinct from resources.

Use `StandaloneCSS` to check resource-free print-design sheets before combining
them. This excludes imports/resource lookups but does not validate consumer CSS
properties; preparation performs that separate admission check.
