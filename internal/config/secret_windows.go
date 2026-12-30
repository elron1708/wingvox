package config

import (
	"encoding/base64"
	"errors"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

type blob struct {
	size uint32
	data *byte
}

func secret(s string, encrypt bool) (string, error) {
	const prefix = "dpapi:v1:"
	if s == "" || !encrypt && !strings.HasPrefix(s, prefix) {
		return s, nil
	}
	b := []byte(s)
	name := "CryptProtectData"
	if !encrypt {
		var err error
		b, err = base64.StdEncoding.DecodeString(strings.TrimPrefix(s, prefix))
		if err != nil || len(b) == 0 {
			return "", errors.New("Ungültiger geschützter Schlüssel")
		}
		name = "CryptUnprotectData"
	}
	in := blob{uint32(len(b)), &b[0]}
	var out blob
	ok, _, err := syscall.NewLazyDLL("crypt32.dll").NewProc(name).Call(uintptr(unsafe.Pointer(&in)), 0, 0, 0, 0, 1, uintptr(unsafe.Pointer(&out)))
	runtime.KeepAlive(b)
	if ok == 0 {
		return "", err
	}
	defer syscall.NewLazyDLL("kernel32.dll").NewProc("LocalFree").Call(uintptr(unsafe.Pointer(out.data)))
	data := unsafe.Slice(out.data, out.size)
	if encrypt {
		return prefix + base64.StdEncoding.EncodeToString(data), nil
	}
	return string(data), nil
}
