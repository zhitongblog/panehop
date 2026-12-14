package clipboard

const MaxTextBytes = 512 * 1024 // 512 KB cap to keep WebRTC DataChannel responsive

// ReadText returns the current plain-text content of the OS clipboard.
func ReadText() (string, error) {
	s, err := platformReadText()
	if err != nil {
		return "", err
	}
	if len(s) > MaxTextBytes {
		s = s[:MaxTextBytes]
	}
	return s, nil
}

// WriteText sets the OS clipboard to the provided plain-text content.
func WriteText(text string) error {
	if len(text) > MaxTextBytes {
		text = text[:MaxTextBytes]
	}
	return platformWriteText(text)
}
