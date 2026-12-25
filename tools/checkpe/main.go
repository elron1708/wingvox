// checkpe prueft die tatsaechlich gebaute Windows-EXE auf Subsystem,
// Manifest (Common Controls 6, asInvoker, DPI), Icon und Versionsinformationen.
// Aufruf: go run ./tools/checkpe -exe Wingvox.exe
package main

import (
	"bytes"
	"debug/pe"
	"encoding/binary"
	"flag"
	"fmt"
	"os"
	"strings"
	"unicode/utf16"
)

func main() {
	exe := flag.String("exe", "Wingvox.exe", "zu pruefende Windows-EXE")
	flag.Parse()
	if err := pruefen(*exe); err != nil {
		fmt.Fprintf(os.Stderr, "CHECKPE FEHLGESCHLAGEN: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("CHECKPE OK:", *exe)
}

func pruefen(pfad string) error {
	f, err := pe.Open(pfad)
	if err != nil {
		return fmt.Errorf("PE oeffnen: %w", err)
	}
	defer f.Close()
	roh, err := os.ReadFile(pfad)
	if err != nil {
		return err
	}
	var subsystem uint16
	var resRVA uint32
	switch oh := f.OptionalHeader.(type) {
	case *pe.OptionalHeader32:
		subsystem = oh.Subsystem
		resRVA = oh.DataDirectory[2].VirtualAddress
	case *pe.OptionalHeader64:
		subsystem = oh.Subsystem
		resRVA = oh.DataDirectory[2].VirtualAddress
	default:
		return fmt.Errorf("unbekannter OptionalHeader")
	}
	if subsystem != pe.IMAGE_SUBSYSTEM_WINDOWS_GUI {
		return fmt.Errorf("Subsystem=%d, erwartet WINDOWS_GUI (2)", subsystem)
	}
	if resRVA == 0 {
		return fmt.Errorf("keine Ressourcen-Sektion")
	}
	res, err := leseRessourcen(f, roh, resRVA)
	if err != nil {
		return err
	}
	manifest, ok := res[24][1]
	if !ok || len(manifest) == 0 {
		return fmt.Errorf("Manifest-Ressource (Typ 24, ID 1) fehlt")
	}
	ms := string(manifest)
	for _, pflicht := range []string{
		"Microsoft.Windows.Common-Controls",
		`version="6.0.0.0"`,
		`level="asInvoker"`,
		"dpiAware",
	} {
		if !strings.Contains(ms, pflicht) {
			return fmt.Errorf("Manifest enthaelt %q nicht", pflicht)
		}
	}
	if _, ok := res[14][2]; !ok {
		return fmt.Errorf("Icon-Gruppe (Typ 14, ID 2) fehlt")
	}
	if len(res[3]) == 0 {
		return fmt.Errorf("Icon-Bilder (Typ 3) fehlen")
	}
	ver, ok := res[16][1]
	if !ok || len(ver) == 0 {
		return fmt.Errorf("Versionsressource (Typ 16, ID 1) fehlt")
	}
	if !bytes.Contains(ver, utf16le("VS_VERSION_INFO")) {
		return fmt.Errorf("Versionsressource ohne VS_VERSION_INFO")
	}
	if !bytes.Contains(ver, utf16le("FileVersion")) || !bytes.Contains(ver, utf16le("1.3.14.0")) {
		return fmt.Errorf("Versionsressource ohne FileVersion 1.3.14.0")
	}
	if !bytes.Contains(ver, utf16le("Wingvox")) {
		return fmt.Errorf("Versionsressource ohne Produktname Wingvox")
	}
	fmt.Printf("Subsystem: WINDOWS_GUI; Manifest: Common Controls 6, asInvoker, DPI; Icon-Gruppe 2; Version: 1.3.14.0\n")
	return nil
}

func utf16le(s string) []byte {
	u := utf16.Encode([]rune(s))
	b := make([]byte, len(u)*2)
	for i, c := range u {
		binary.LittleEndian.PutUint16(b[i*2:], c)
	}
	return b
}

func rvaZuOffset(f *pe.File, rva uint32) (int, bool) {
	for _, s := range f.Sections {
		if rva >= s.VirtualAddress && rva < s.VirtualAddress+s.Size {
			off := int(s.Offset) + int(rva-s.VirtualAddress)
			return off, true
		}
	}
	return 0, false
}

func leseRessourcen(f *pe.File, roh []byte, resRVA uint32) (map[uint32]map[uint32][]byte, error) {
	base, ok := rvaZuOffset(f, resRVA)
	if !ok {
		return nil, fmt.Errorf("Ressourcen-RVA nicht abbildbar")
	}
	out := map[uint32]map[uint32][]byte{}
	if err := leseDir(f, roh, resRVA, base, nil, out); err != nil {
		return nil, err
	}
	return out, nil
}

func leseDir(f *pe.File, roh []byte, resRVA uint32, dirOff int, pfad []uint32, out map[uint32]map[uint32][]byte) error {
	if dirOff < 0 || dirOff+16 > len(roh) {
		return fmt.Errorf("Ressourcenverzeichnis ausserhalb der Datei")
	}
	nNamed := int(binary.LittleEndian.Uint16(roh[dirOff+12 : dirOff+14]))
	nID := int(binary.LittleEndian.Uint16(roh[dirOff+14 : dirOff+16]))
	total := nNamed + nID
	if dirOff+16+total*8 > len(roh) {
		return fmt.Errorf("Ressourceneintraege ausserhalb der Datei")
	}
	for i := 0; i < total; i++ {
		e := dirOff + 16 + i*8
		name := binary.LittleEndian.Uint32(roh[e : e+4])
		val := binary.LittleEndian.Uint32(roh[e+4 : e+8])
		next := append(append([]uint32{}, pfad...), name)
		if val&0x80000000 != 0 {
			subRVA := resRVA + (val & 0x7fffffff)
			subOff, ok := rvaZuOffset(f, subRVA)
			if !ok {
				return fmt.Errorf("Unterverzeichnis nicht abbildbar")
			}
			if err := leseDir(f, roh, resRVA, subOff, next, out); err != nil {
				return err
			}
			continue
		}
		dOff, ok := rvaZuOffset(f, resRVA+val)
		if !ok || dOff+16 > len(roh) {
			return fmt.Errorf("Ressourcen-Dateneintrag ungueltig")
		}
		dataRVA := binary.LittleEndian.Uint32(roh[dOff : dOff+4])
		size := binary.LittleEndian.Uint32(roh[dOff+4 : dOff+8])
		dateiOff, ok := rvaZuOffset(f, dataRVA)
		if !ok || dateiOff+int(size) > len(roh) {
			return fmt.Errorf("Ressourcendaten ausserhalb der Datei")
		}
		if len(next) >= 2 {
			t, id := next[0], next[1]
			if out[t] == nil {
				out[t] = map[uint32][]byte{}
			}
			if _, vorhanden := out[t][id]; !vorhanden {
				out[t][id] = append([]byte(nil), roh[dateiOff:dateiOff+int(size)]...)
			}
		}
	}
	return nil
}
