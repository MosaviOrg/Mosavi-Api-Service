package repo

import "testing"

// TestDAURegionCountsDerivation verifies the derivation logic of the DAU regional split:
// Android mainland = cn_apk + gp_cn; all-platform mainland / overseas = the corresponding parts of iOS + Android.
// The case values are taken from a production measurement on 2026-07-06.
func TestDAURegionCountsDerivation(t *testing.T) {
	rc := DAURegionCounts{
		IOSDomestic:     2693,
		IOSOverseas:     777,
		AndroidCNAPK:    2024,
		AndroidGPCN:     2161,
		AndroidOverseas: 974,
	}

	if got, want := rc.AndroidDomestic(), 2024+2161; got != want {
		t.Errorf("AndroidDomestic() = %d, want %d", got, want)
	}
	if got, want := rc.Domestic(), 2693+2024+2161; got != want {
		t.Errorf("Domestic() = %d, want %d", got, want)
	}
	if got, want := rc.Overseas(), 777+974; got != want {
		t.Errorf("Overseas() = %d, want %d", got, want)
	}

	// Acceptance invariants: iOS mainland + overseas == iOS total; the three Android subdivisions == Android total;
	// all-platform mainland + overseas == all-platform DAU.
	iosTotal := rc.IOSDomestic + rc.IOSOverseas
	androidTotal := rc.AndroidCNAPK + rc.AndroidGPCN + rc.AndroidOverseas
	if rc.Domestic()+rc.Overseas() != iosTotal+androidTotal {
		t.Errorf("domestic+overseas (%d) != iosTotal+androidTotal (%d)",
			rc.Domestic()+rc.Overseas(), iosTotal+androidTotal)
	}
	if rc.AndroidDomestic()+rc.AndroidOverseas != androidTotal {
		t.Errorf("androidDomestic+androidOverseas (%d) != androidTotal (%d)",
			rc.AndroidDomestic()+rc.AndroidOverseas, androidTotal)
	}
}
