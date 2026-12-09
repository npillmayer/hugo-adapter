package resources

import "testing"

func TestStandaloneCSSConcatenationBoundary(t *testing.T) {
	for _, css := range []string{"", "/* url(fake.png) @import 'fake.css' */", `p {content:'url(fake.png) @import'; color:red}`, "p {color:red}\nh1 {margin:0}"} {
		if err := StandaloneCSS([]byte(css)); err != nil {
			t.Fatalf("valid standalone CSS %q: %v", css, err)
		}
	}
	for _, css := range []string{"p", "p {} trailing", "p {color:red", "p {} /*", `@import "other.css";`, `p {background:url(a.png)}`, `@media print {p {color:red}}`, `p {src:local(Body)}`} {
		if err := StandaloneCSS([]byte(css)); err == nil {
			t.Fatalf("accepted incomplete/resource CSS %q", css)
		}
	}
}
