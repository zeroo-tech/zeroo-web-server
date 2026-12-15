package gbcode

import "testing"

func TestDecodeAndClassify(t *testing.T) {
	cases := []struct {
		code            string
		center, typ     string
		isGroup, isChan bool
		isBusinessGroup bool
	}{
		{"34020000002000000001", "34020000", "200", false, false, false},
		{"34020000002150000001", "34020000", "215", true, false, true},
		{"34020000002160000001", "34020000", "216", true, false, false},
		{"34020000001310000001", "34020000", "131", false, true, false},
	}
	for _, c := range cases {
		p, ok := Decode(c.code)
		if !ok {
			t.Fatalf("decode %s failed", c.code)
		}
		if p.Center != c.center || p.Type != c.typ {
			t.Fatalf("%s => %+v", c.code, p)
		}
		if IsGroupNode(c.code) != c.isGroup || IsChannel(c.code) != c.isChan || IsBusinessGroup(c.code) != c.isBusinessGroup {
			t.Fatalf("classify %s wrong", c.code)
		}
	}
}

func TestInvalid(t *testing.T) {
	for _, s := range []string{"", "123", "3402000000200000000x", "340200000020000000011"} {
		if Valid(s) {
			t.Fatalf("expected invalid: %q", s)
		}
		if _, ok := Decode(s); ok {
			t.Fatalf("decode should fail: %q", s)
		}
		if TypeCode(s) != "" {
			t.Fatalf("type code should be empty: %q", s)
		}
	}
}

func TestNew(t *testing.T) {
	got := New("34020000"+"00", TypeCamera, "0", 1)
	if got != "34020000001310000001" {
		t.Fatalf("New = %s", got)
	}
	got = New("34020000"+"00", TypeCamera, "0", 999999)
	if got != "34020000001310999999" {
		t.Fatalf("New max = %s", got)
	}
}

func TestRegionHelpers(t *testing.T) {
	if CenterOfRegion("34") != "34000000" {
		t.Fatalf("center 34")
	}
	if CenterOfRegion("3402") != "34020000" {
		t.Fatalf("center 3402")
	}
	if CenterOfRegion("340203") != "34020300" {
		t.Fatalf("center 340203")
	}
	if RegionNode("340203", "00", "0") != "34020300002160000000" {
		t.Fatalf("region node = %s", RegionNode("340203", "00", "0"))
	}
}

func TestDicts(t *testing.T) {
	if !ValidIndustry("00") || ValidIndustry("15") {
		t.Fatalf("industry dict check failed")
	}
	if !ValidNetwork("0") || !ValidNetwork("9") || ValidNetwork("A") {
		t.Fatalf("network dict check failed")
	}
	if !ValidDeviceType("131") || !ValidDeviceType("143") || ValidDeviceType("144") || ValidDeviceType("200") {
		t.Fatalf("device type dict check failed")
	}
	if !ValidPlatformType("200") || !ValidPlatformType("211") || ValidPlatformType("212") || ValidPlatformType("215") {
		t.Fatalf("platform type dict check failed")
	}
	if TypeName("215") != "业务分组" || TypeName("132") != "网络摄像机（IPC）" {
		t.Fatalf("type name failed")
	}
}
