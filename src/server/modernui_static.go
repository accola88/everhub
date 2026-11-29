package server

// License: GPL-3.0 or later
//
// The files of the modern UI (static/ui) are served with "Cache-Control: no-cache": the browser keeps them but asks
// again on every load (a 304 without body when nothing changed). Without it the browser decides by itself how long a
// file stays fresh, and after an update of the package a page module loaded later (a device page) could still come
// from the old version. The rest of /static stays as upstream serves it.

import "net/http"

// setModernUiStaticRoutes registers /static/ui/ before the upstream /static/ handler takes it (the longer pattern wins)
func setModernUiStaticRoutes(r *http.ServeMux) {
	files := http.StripPrefix("/static/", http.FileServer(http.Dir("./static")))
	r.Handle("/static/ui/", noCache(files))
}

func noCache(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		next.ServeHTTP(w, r)
	})
}
