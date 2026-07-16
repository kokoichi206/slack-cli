package releaseguard

import "testing"

func TestParseTag(t *testing.T) {
	ok := map[string]Version{
		"v0.1.0":   {0, 1, 0},
		"v1.2.3":   {1, 2, 3},
		"v10.20.0": {10, 20, 0},
	}
	for tag, want := range ok {
		got, err := ParseTag(tag)
		if err != nil || got != want {
			t.Errorf("ParseTag(%q) = %+v, %v", tag, got, err)
		}
	}

	bad := []string{"1.2.3", "v1.2", "v1.2.3-rc1", "v01.2.3", "vx.y.z", "v1.2.3.4"}
	for _, tag := range bad {
		if _, err := ParseTag(tag); err == nil {
			t.Errorf("ParseTag(%q) expected error", tag)
		}
	}
}

func TestValidate(t *testing.T) {
	const base = "abc123"

	if err := Validate("v1.0.0", base, base, []string{"v0.9.0"}); err != nil {
		t.Errorf("valid monotonic tag rejected: %v", err)
	}
	if err := Validate("v1.0.0", "deadbeef", base, nil); err == nil {
		t.Error("tag not on base should be rejected")
	}
	if err := Validate("v1.0.0", base, base, []string{"v1.0.0", "v1.2.0"}); err == nil {
		t.Error("tag not newer than existing should be rejected")
	}
	// パースできない既存タグは無視される。
	if err := Validate("v1.0.0", base, base, []string{"nightly", "v0.1.0"}); err != nil {
		t.Errorf("unparseable existing tag should be ignored: %v", err)
	}
}
