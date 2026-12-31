//go:build !linux || (!amd64 && !arm64) || android

package scan

func platformScan(string) Result { return Failure("unsupported_platform") }

func platformRead(string, int) ([]byte, string) { return nil, "unsupported_platform" }
