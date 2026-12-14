//go:build !darwin && !windows

package clipboard

func platformReadText() (string, error) { return "", nil }
func platformWriteText(_ string) error  { return nil }
