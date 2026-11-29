package version

import "testing"

func restore(t *testing.T) {
	oldVersion, oldUpstream, oldCommit, oldModified, oldInfo := Version, UpstreamVersion, Commit, CommitModified, buildInfo
	t.Cleanup(func() {
		Version, UpstreamVersion, Commit, CommitModified, buildInfo = oldVersion, oldUpstream, oldCommit, oldModified, oldInfo
	})
}

func TestGetProductFromLdflags(t *testing.T) {
	restore(t)
	Version, UpstreamVersion, Commit, CommitModified = "1.2.3", "0.9.5", "544c6842abcdef", "true"
	buildInfo = &BuildInfo{Revision: "ignored", Modified: false}
	p := GetProduct()
	if p.Name != "EverHub" || p.Version != "1.2.3" || p.Upstream != "0.9.5" || p.Revision != "544c684" || !p.Modified {
		t.Errorf("GetProduct() = %+v", p)
	}
}

// a build without ldflags keeps the fallbacks: upstream's "0.0.0", no upstream version, the VCS revision of the build
func TestGetProductFallbacks(t *testing.T) {
	restore(t)
	Version, UpstreamVersion, Commit, CommitModified = "0.0.0", "", "", ""
	buildInfo = &BuildInfo{Revision: "abc1234", Modified: true}
	p := GetProduct()
	if p.Version != "0.0.0" || p.Upstream != "" || p.Revision != "abc1234" || !p.Modified {
		t.Errorf("fallback = %+v", p)
	}
	buildInfo = nil // Init was not called, or the binary has no build info
	if p := GetProduct(); p.Revision != "" || p.Modified {
		t.Errorf("no build info = %+v", p)
	}
}
