# Loading and editing adapter settings

Use `Load` to open a saved adapter YAML file. Document edits return new validated
values; they do not write until `Save`. Keep the returned document after each
operation so subsequent edits use the correct loaded revision.

## Change and activate a proof

This example assumes the publication `book` already exists:

```go
package example

import "github.com/npillmayer/hugo-adapter/internal/project"

func selectChapter(settings string) error {
    d, err := project.Load(settings)
    if err != nil {
        return err
    }
    publication := "book"
    paths := []string{"/book/02-structure"}
    root := project.OmitRoot
    d, err = d.EditProof("chapter-2", project.ProofEdit{
        Publication: &publication, Include: &paths, RootContent: &root,
    })
    if err != nil {
        return err
    }
    d, err = d.Use("chapter-2")
    if err != nil {
        return err
    }
    _, err = d.Save()
    return err
}
```

An include edit replaces the entire selection. Editing a proof does not activate
it; `Use` is explicit. Nil edit fields preserve existing values. `Save` rejects
concurrent changes with `workspace.ErrConflict`; reload and review before retrying.
`New` and `Parse` create unsaved documents whose empty revision permits creation
only, not replacement of an existing settings file.

## Resolve paths and environments

`Resolve(baseEnv)` produces active proof intent and captured Hugo context without
running Hugo. `InspectionContext(baseEnv)` works before a proof exists.
`ResolvePipeline(baseEnv)` resolves the selected design/tools/catalog settings;
it neither discovers fonts nor verifies tool versions or design bytes.

Saved filesystem paths resolve beside the settings file. `EditSite` takes an
absolute caller directory for path arguments; Hugo config filenames/directories
remain source-relative. `PrepareAssembly` captures an external resource-cache
config and returns an edited document that must be saved.

Pass the base environment explicitly. `Overrides.Apply(nil)` starts empty;
`Environment.Entries()` exposes actual values for child processes. Formatting and
JSON redact an Environment, but `Document.Bytes()` and `Settings()` contain private
saved values and must not be used as public reports.

See the [CLI guide](../../doc/PIPELINE-CLI.md) for creating settings from scratch.
