//go:build !darwin && !windows

package capture

import (
	"context"
	"errors"
)

type unsupportedSource struct{}

func newPlatformSource() VideoSource {
	return &unsupportedSource{}
}

func (u *unsupportedSource) Start(_ context.Context, _ Config) (<-chan Frame, error) {
	return nil, errors.New("native Linux PipeWire/X11 capture is not implemented yet; use --mock for testing")
}

func (u *unsupportedSource) RequestKeyframe() {}
func (u *unsupportedSource) Close() error     { return nil }
