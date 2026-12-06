//go:build darwin

package input

import "testing"

func TestDarwinModifierFlagsAndKeymap(t *testing.T) {
	down := map[string]bool{
		"ShiftLeft": true,
		"MetaLeft":  true,
	}
	flags := darwinFlagsForState(down, false, "KeyC")
	if flags&cgFlagShift == 0 || flags&cgFlagCommand == 0 {
		t.Fatalf("expected Shift+Command flags, got 0x%x", flags)
	}
	if flags&cgFlagNumericPad != 0 {
		t.Fatalf("unexpected NumericPad flag for KeyC")
	}

	numFlags := darwinFlagsForState(map[string]bool{}, true, "Numpad5")
	if numFlags&cgFlagNumericPad == 0 || numFlags&cgFlagAlphaShift == 0 {
		t.Fatalf("expected NumericPad+AlphaShift flags, got 0x%x", numFlags)
	}

	required := []string{"Numpad0", "Numpad9", "NumpadEnter", "NumpadAdd", "NumpadDivide", "NumLock", "Insert", "IntlBackslash"}
	for _, code := range required {
		if _, ok := darwinKeyMap[code]; !ok {
			t.Errorf("darwinKeyMap missing %q", code)
		}
	}
}
