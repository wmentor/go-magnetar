package cmd

import (
	"fmt"
	"io"

	"github.com/alecthomas/kong"
	"github.com/pkg/errors"

	"github.com/wmentor/go-magnetar/internal/backup"
	"github.com/wmentor/go-magnetar/internal/printer"
)

// fileFlag is a flag with an optional file name.
type fileFlag struct {
	Given bool
	Path  string
}

// Decode implements kong.MapperValue. It is called only if the flag is given.
func (f *fileFlag) Decode(ctx *kong.DecodeContext) error {
	f.Given = true

	if !ctx.Scan.Peek().IsValue() {
		return nil
	}

	if err := ctx.Scan.PopValueInto("file", &f.Path); err != nil {
		return err
	}

	if f.Path != "" {
		f.Path = kong.ExpandPath(f.Path)
	}

	return nil
}

// backupFlow runs --backup or --restore.
func backupFlow(g *Globals, out io.Writer, p printer.Printer) error {
	if len(g.Prompt) > 0 {
		return errors.Errorf("--backup and --restore don't accept a prompt: %q", g.Prompt)
	}

	if g.Restore != "" {
		if err := backup.Restore(g.ConfigDir, g.Restore, p); err != nil {
			return errors.Wrap(err, "restore failed")
		}

		fmt.Fprintf(out, "Restored %s from %s\n", g.ConfigDir, g.Restore)

		return nil
	}

	path, err := backup.Create(g.ConfigDir, g.Backup.Path, p)
	if err != nil {
		return errors.Wrap(err, "backup failed")
	}

	fmt.Fprintf(out, "Saved %s to %s\n", g.ConfigDir, path)

	return nil
}
