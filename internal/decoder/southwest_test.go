package decoder

import "testing"

func TestSouthwestTakeoffReport(t *testing.T) {
	r, o := alaska(t, "22", "OFF02\r\nKMDW,KLAS,1820,29.0")
	if r.Kind != KindOps || o.Event != "OFF" || o.Origin != "KMDW" || o.Dest != "KLAS" || o.Off != "1820" || o.Airline != "Southwest" {
		t.Fatalf("%v %+v", r.Kind, o)
	}
	if r.Summary == "" || r.Summary[:9] != "Southwest" {
		t.Errorf("summary %q", r.Summary)
	}
	// anything else on that label is left alone
	if r, _ := alaska(t, "22", "OFF02\r\nKMDW,KLAS,25XX,29.0"); r.Kind == KindOps {
		t.Errorf("a bad time was read: %q", r.Summary)
	}
}
