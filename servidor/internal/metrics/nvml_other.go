//go:build !linux && !windows

package metrics

import "errors"

func openNVML() (nvmlLib, error) { return nil, errors.New("nvml: sistema não suportado") }
