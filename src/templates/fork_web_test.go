package templates

// Package: templates
// The pages EverHub still serves from web/ are the sign-in page (login.html), the XENEON EDGE kiosk page (xeneon.html with
// its widgets xeneon-*.html) and the error page (404.html); every other classic page is redirected to the modern UI.
// The package therefore ships only these templates and what they use. This test checks that such a set works: it is
// parsed the way Init parses web/, and every template it refers to is defined in it. It checks the repository's web/
// by default; the package build points EVERHUB_WEB_DIR at the directory it is about to ship.
// License: GPL-3.0 or later

import (
	"html/template"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestWebTemplatesStandAlone(t *testing.T) {
	dir := os.Getenv("EVERHUB_WEB_DIR")
	if dir == "" {
		dir = "../../web"
	}
	files, err := filepath.Glob(filepath.Join(dir, "*.html"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no templates in %s", dir)
	}
	tpl, err := template.ParseFiles(files...) // as Init does: Fatal when this fails
	if err != nil {
		t.Fatalf("templates do not parse: %v", err)
	}
	for _, page := range []string{"login.html", "xeneon.html", "404.html"} {
		if tpl.Lookup(page) == nil {
			t.Errorf("%s is missing: the server executes it", page)
		}
	}

	// {{ template "name" }} and RenderTemplate "name" in the files
	ref := regexp.MustCompile(`\{\{-?\s*template\s+"([^"]+)"|RenderTemplate\s+"([^"]+)"`)
	for _, file := range files {
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range ref.FindAllStringSubmatch(string(src), -1) {
			if name := m[1] + m[2]; tpl.Lookup(name) == nil {
				t.Errorf("%s uses the template %q, which is not defined in %s", filepath.Base(file), name, dir)
			}
		}
	}

	// the widgets the kiosk page renders by name (xeneon.html: RenderTemplate $widget.Widget.Template) are the files xeneon-*.html
	widgets := regexp.MustCompile(`"(xeneon-[a-z-]+)(?:\.html)?"`)
	src, err := os.ReadFile("../devices/xeneonedge/xeneonedge.go")
	if err != nil {
		t.Skip("device sources not next to the templates")
	}
	for _, m := range widgets.FindAllStringSubmatch(string(src), -1) {
		if tpl.Lookup(m[1]) == nil && tpl.Lookup(m[1]+".html") == nil && !strings.HasPrefix(m[1], "xeneon-edge") {
			t.Errorf("widget %q of the XENEON EDGE driver has no template in %s", m[1], dir)
		}
	}
}
