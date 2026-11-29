package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const packedWindowsTarget = "windows-amd64"

func runUpdateFlags(args []string) error {
	if len(args) != 0 {
		return errors.New("usage: mygo update-flags")
	}
	c, err := loadConfig(".")
	if err != nil {
		return err
	}
	if c.Updates != nil {
		fmt.Println(strings.TrimSpace(stagedUpdateFlags(c)))
	}
	return nil
}

func stagedUpdateFlags(c *Config) string {
	return updateFlags(c, packedWindowsTarget) +
		" -X github.com/egoist/mygo.production=1 -X github.com/egoist/mygo.packageRequireSignedManifest=yes"
}

func runPackUpdate(args []string) error {
	fs := newFlags("pack-update", "-input dir -output dir", "Sign the complete contents of a staged Windows x64 distribution.")
	input := fs.String("input", "", "directory containing only installed application files")
	output := fs.String("output", "", "new directory for the signed update assets")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *input == "" || *output == "" || fs.NArg() != 0 {
		return errors.New("pack-update requires -input and -output")
	}
	c, err := loadConfig(".")
	if err != nil {
		return err
	}
	if c.Updates == nil {
		return errors.New("pack-update requires updates configuration")
	}
	key, err := c.signingKey()
	if err != nil {
		return err
	}
	if key == nil {
		return errors.New("pack-update requires MYGO_UPDATER_PRIVATE_KEY")
	}
	info, err := os.ReadDir(*input)
	if err != nil {
		return err
	}
	if len(info) == 0 {
		return errors.New("the staged distribution is empty")
	}
	entries := make([]string, 0, len(info))
	for _, e := range info {
		entries = append(entries, e.Name())
	}
	if err := os.Mkdir(*output, 0o755); err != nil {
		return err
	}
	files, err := writeArchiveFrom(c, *output, *input, packedWindowsTarget, entries)
	if err != nil {
		return err
	}
	for _, file := range files {
		fmt.Println(filepath.Clean(file))
	}
	return nil
}
