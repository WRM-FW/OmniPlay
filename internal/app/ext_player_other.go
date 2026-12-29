//go:build !windows

package app

// installedExes is Windows registry data; OmniPlay ships Windows-only, this
// stub only keeps the package compiling for tests on other systems.
func installedExes() map[string]string { return nil }
