package cli

import (
	"context"
	"fmt"
	"github.com/twentyideas/changesaga/internal/livingid"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func whiteboardExportCommand(ctx context.Context, args []string, out io.Writer) error {
	flags := commandFlags("whiteboard export", commandUsage["whiteboard export"], out)
	id := flags.String("id", "", "whiteboard document ID")
	level := flags.String("level", "", "root level ID; default authored initial/first")
	output := flags.String("output", "", "SVG destination outside the Saga")
	if err := flags.Parse(normalizeLivingArgs(args)); err != nil {
		return err
	}
	if flags.NArg() != 1 || !livingid.ValidID(*id) || !strings.EqualFold(filepath.Ext(*output), ".svg") {
		return fmt.Errorf("requires --id, --output FILE.svg and one Saga path")
	}
	root := flags.Arg(0)
	manifest, err := saga.ReadManifest(root)
	if err != nil {
		return err
	}
	if manifest.Version != 5 {
		return fmt.Errorf("whiteboards require a v5 Saga")
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return err
	}
	realRoot, err = filepath.Abs(realRoot)
	if err != nil {
		return err
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(*output))
	if err != nil {
		return err
	}
	parent, err = filepath.Abs(parent)
	if err != nil {
		return err
	}
	relative, err := filepath.Rel(realRoot, parent)
	if err != nil {
		return err
	}
	if relative == "." || relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return fmt.Errorf("export destination must be outside the Saga to preserve authored files and pins")
	}
	data, err := requirements.ExportWhiteboard(root, manifest.ID, *id, *level)
	if err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	file, err := os.CreateTemp(parent, ".whiteboard-export-*.svg")
	if err != nil {
		return err
	}
	name := file.Name()
	defer os.Remove(name)
	if _, err = file.Write(data); err != nil {
		file.Close()
		return err
	}
	if err = file.Chmod(0644); err != nil {
		file.Close()
		return err
	}
	if err = file.Close(); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if err = os.Rename(name, filepath.Join(parent, filepath.Base(*output))); err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, *output)
	return err
}
