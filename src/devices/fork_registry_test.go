package devices

import "testing"

// every fork product is in the registry, and a fork id that upstream also registers must be declared in forkOverrides
func TestForkRegistryOverridesAreDeclared(t *testing.T) {
	for id, p := range forkProducts {
		if got, ok := deviceRegisterMap[id]; !ok || got.Name != p.Name {
			t.Errorf("fork product %d (%s) is not registered", id, p.Name)
		}
		if upstreamProducts[id] {
			if _, ok := forkOverrides[id]; !ok {
				t.Errorf("upstream now registers %d too: decide which driver serves it and list it in forkOverrides", id)
			}
		}
	}
	for id := range forkOverrides {
		if !upstreamProducts[id] {
			t.Errorf("forkOverrides lists %d, but upstream no longer registers it: remove the override", id)
		}
		if _, ok := forkProducts[id]; !ok {
			t.Errorf("forkOverrides lists %d without a fork product", id)
		}
	}
}
