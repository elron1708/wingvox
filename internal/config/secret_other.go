//go:build !windows

package config

func secret(s string, encrypt bool) (string, error) { return s, nil }
