package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"reflect"

	"github.com/akavel/rsrc/binutil"
	"github.com/akavel/rsrc/coff"
	"github.com/akavel/rsrc/ico"
)

// Die COFF-Schreiblogik folgt dem Paket github.com/akavel/rsrc (v0.10.2,
// MIT-Lizenz), dessen interne Writer-Funktion nicht importierbar ist.
// Copyright (c) 2013-2017 The rsrc Authors. Lizenztext: tools/mkwinres/LICENSE-rsrc.txt
func schreibeRessourcen(datei, arch string, manifest []byte, icoPfad string, version []byte) error {
	lastid := uint16(0)
	newid := func() uint16 {
		lastid++
		return lastid
	}
	out := coff.NewRSRC()
	if err := out.Arch(arch); err != nil {
		return err
	}
	out.AddResource(coff.RT_MANIFEST, newid(), bytes.NewReader(manifest))

	f, err := os.Open(icoPfad)
	if err != nil {
		return err
	}
	defer f.Close()
	icons, err := ico.DecodeHeaders(f)
	if err != nil {
		return err
	}
	if len(icons) > 0 {
		group := grpIconDir{ICONDIR: ico.ICONDIR{Type: 1, Count: uint16(len(icons))}}
		gid := newid()
		for _, icon := range icons {
			id := newid()
			r := new(bytes.Reader)
			buf := make([]byte, icon.BytesInRes)
			if _, err := f.ReadAt(buf, int64(icon.ImageOffset)); err != nil {
				return err
			}
			r = bytes.NewReader(buf)
			out.AddResource(coff.RT_ICON, id, r)
			group.Entries = append(group.Entries, grpIconEntry{icon.IconDirEntryCommon, id})
		}
		out.AddResource(coff.RT_GROUP_ICON, gid, group)
	}
	const rtVersion = 16
	out.AddResource(rtVersion, 1, bytes.NewReader(version))

	out.Freeze()
	zw, err := os.Create(datei)
	if err != nil {
		return err
	}
	defer zw.Close()
	w := binutil.Writer{W: zw}
	binutil.Walk(out, func(v reflect.Value, path string) error {
		if binutil.Plain(v.Kind()) {
			w.WriteLE(v.Interface())
			return nil
		}
		if vv, ok := v.Interface().(binutil.SizedReader); ok {
			w.WriteFromSized(vv)
			return binutil.WALK_SKIP
		}
		return nil
	})
	if w.Err != nil {
		return fmt.Errorf("Ressourcen schreiben: %w", w.Err)
	}
	return nil
}

type grpIconDir struct {
	ico.ICONDIR
	Entries []grpIconEntry
}

func (g grpIconDir) Size() int64 {
	return int64(binary.Size(g.ICONDIR) + len(g.Entries)*binary.Size(grpIconEntry{}))
}

type grpIconEntry struct {
	ico.IconDirEntryCommon
	Id uint16
}

func utf16z(s string) []byte {
	var b bytes.Buffer
	for _, r := range s {
		_ = binary.Write(&b, binary.LittleEndian, uint16(r))
	}
	b.Write([]byte{0, 0})
	return b.Bytes()
}

func pad4(b *bytes.Buffer) {
	for b.Len()%4 != 0 {
		b.WriteByte(0)
	}
}

// versionBlock erzeugt einen VS_VERSIONINFO-Block (wLength wird gesetzt).
func versionBlock(key string, wValueLength, wType uint16, value, children []byte, textValue bool) []byte {
	var b bytes.Buffer
	b.Write([]byte{0, 0, 0, 0, 0, 0})
	b.Write(utf16z(key))
	pad4(&b)
	b.Write(value)
	if !textValue {
		pad4(&b)
	}
	b.Write(children)
	if textValue {
		pad4(&b)
	}
	out := b.Bytes()
	binary.LittleEndian.PutUint16(out[0:2], uint16(len(out)))
	binary.LittleEndian.PutUint16(out[2:4], wValueLength)
	binary.LittleEndian.PutUint16(out[4:6], wType)
	return out
}

func versionString(key, value string) []byte {
	val := utf16z(value)
	return versionBlock(key, uint16(len(val)/2), 1, val, nil, true)
}

func versionRessource() []byte {
	fixed := make([]byte, 52)
	le := binary.LittleEndian
	le.PutUint32(fixed[0:4], 0xFEEF04BD)
	le.PutUint32(fixed[4:8], 0x00010000)
	le.PutUint32(fixed[8:12], 0x00010005)
	le.PutUint32(fixed[12:16], 0x00200000)
	le.PutUint32(fixed[16:20], 0x00010005)
	le.PutUint32(fixed[20:24], 0x00200000)
	le.PutUint32(fixed[24:28], 0x0000003F)
	le.PutUint32(fixed[28:32], 0x00000000)
	le.PutUint32(fixed[32:36], 0x00040004) // VOS_NT_WINDOWS32
	le.PutUint32(fixed[36:40], 0x00000001) // VFT_APP
	le.PutUint32(fixed[40:44], 0x00000000)
	le.PutUint32(fixed[44:48], 0x00000000)
	le.PutUint32(fixed[48:52], 0x00000000)

	eintraege := [][2]string{
		{"CompanyName", "Wingvox (Hobby-Projekt, inoffiziell)"},
		{"FileDescription", "Wingvox - KI-Begleiter fuer Galaxy Unwritten"},
		{"FileVersion", "1.5.32.0"},
		{"InternalName", "Wingvox"},
		{"LegalCopyright", "GPLv3 - inoffizielles Hobby-Projekt"},
		{"OriginalFilename", "Wingvox.exe"},
		{"ProductName", "Wingvox"},
		{"ProductVersion", "1.5.32.0"},
	}
	var strs bytes.Buffer
	for _, e := range eintraege {
		strs.Write(versionString(e[0], e[1]))
	}
	table := versionBlock("040904b0", 0, 1, nil, strs.Bytes(), false)
	stringInfo := versionBlock("StringFileInfo", 0, 1, nil, table, false)

	var translation bytes.Buffer
	_ = binary.Write(&translation, binary.LittleEndian, uint16(0x0409))
	_ = binary.Write(&translation, binary.LittleEndian, uint16(1200))
	varInfo := versionBlock("VarFileInfo", 0, 1, nil, versionBlock("Translation", 4, 0, translation.Bytes(), nil, false), false)

	var children bytes.Buffer
	children.Write(stringInfo)
	children.Write(varInfo)
	return versionBlock("VS_VERSION_INFO", 52, 0, fixed, children.Bytes(), false)
}
