//go:build !linux || (!amd64 && !arm64) || android

package scan

func platformScan(string) Result { return Failure("unsupported_platform") }
