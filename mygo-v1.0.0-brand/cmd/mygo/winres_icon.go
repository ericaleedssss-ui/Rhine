package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
)

func runWindowsIcon(args []string) error {
	fs := newFlags("windows-icon", "-ico input.ico -o output.syso", "Write the original ICO frames into an x64 Go link object.")
	input := fs.String("ico", "", "source Windows icon")
	output := fs.String("o", "", "output COFF object")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *input == "" || *output == "" || fs.NArg() != 0 {
		return errors.New("windows-icon requires -ico and -o")
	}
	data, err := os.ReadFile(*input)
	if err != nil {
		return err
	}
	res, err := icoResources(data)
	if err != nil {
		return err
	}
	obj, err := windowsResourceObject(res, 0, "amd64")
	if err != nil {
		return err
	}
	return os.WriteFile(*output, obj, 0o644)
}

func icoResources(data []byte) (map[uint16]map[uint16][]byte, error) {
	const headerSize, entrySize = 6, 16
	le := binary.LittleEndian
	if len(data) < headerSize || le.Uint16(data) != 0 || le.Uint16(data[2:]) != 1 {
		return nil, errors.New("invalid ICO header")
	}
	count := int(le.Uint16(data[4:]))
	end := headerSize + count*entrySize
	if count == 0 || end > len(data) {
		return nil, errors.New("invalid ICO directory")
	}
	icons := make(map[uint16][]byte, count)
	var group bytes.Buffer
	group.Write(data[:headerSize])
	for i := range count {
		entry := data[headerSize+i*entrySize:][:entrySize]
		size, offset := uint64(le.Uint32(entry[8:])), uint64(le.Uint32(entry[12:]))
		if size == 0 || offset < uint64(end) || offset+size > uint64(len(data)) {
			return nil, fmt.Errorf("invalid ICO frame %d", i+1)
		}
		id := uint16(i + 1)
		icons[id] = data[offset : offset+size]
		group.Write(entry[:12])
		_ = binary.Write(&group, le, id)
	}
	return map[uint16]map[uint16][]byte{3: icons, 14: {1: group.Bytes()}}, nil
}
