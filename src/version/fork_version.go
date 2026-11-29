package version

// Package: version
// What EverHub adds to the build information. The version of EverHub itself is upstream's Version (set by -ldflags, see
// Version in version.go); this file holds the name, the upstream release EverHub is based on and the commit it was built
// from. The package build sets them all:
//
//	go build -ldflags "-X OpenLinkHub/src/version.Version=1.2.3 -X OpenLinkHub/src/version.UpstreamVersion=0.9.5 \
//	  -X OpenLinkHub/src/version.Commit=544c6842 -X OpenLinkHub/src/version.CommitModified=true"
//
// License: GPL-3.0 or later

// ProductName is the name users see for this program
const ProductName = "EverHub"

var (
	// UpstreamVersion is the OpenLinkHub release EverHub is based on; empty when the build does not tell
	UpstreamVersion = ""
	// Commit is the commit the program was built from; a build that is not given one reports the VCS revision Go
	// stamps into the binary (a build from a git checkout), or nothing
	Commit = ""
	// CommitModified is "true" when the sources had uncommitted changes (only used together with Commit)
	CommitModified = ""
)

// Product describes this program for the modern UI ("About" in the settings)
type Product struct {
	Name     string `json:"name"`
	Version  string `json:"version"`  // EverHub version; "0.0.0" in a build that was not given one
	Upstream string `json:"upstream"` // OpenLinkHub release EverHub is based on; empty when unknown
	Revision string `json:"revision"` // commit of the build (shortened); empty when unknown
	Modified bool   `json:"modified"` // the sources had uncommitted changes
}

// GetProduct returns the name and the versions of this build
func GetProduct() Product {
	p := Product{Name: ProductName, Version: Version, Upstream: UpstreamVersion}
	switch {
	case Commit != "":
		p.Revision, p.Modified = shortSHA(Commit), CommitModified == "true"
	case buildInfo != nil:
		p.Revision, p.Modified = buildInfo.Revision, buildInfo.Modified
	}
	return p
}
