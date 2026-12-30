package commands

import (
	"errors"
	"io"
	"os"
	"path/filepath"

	"github.com/y-writings/driftline/src/internal/driftline"
)

func runUpdate(source driftline.SourceClient, opts UpdateOptions, stdout io.Writer) error {
	if _, err := os.Lstat(filepath.Join(opts.TargetDir, driftline.AppliedPath)); !errors.Is(err, os.ErrNotExist) {
		return errors.New("cannot run unpinned update with an applied record; use --commit")
	}
	plan, err := driftline.BuildPlan(driftline.PlanOptions{TargetDir: opts.TargetDir, Source: source, ForceKey: opts.ForceKey})
	if err != nil {
		return err
	}
	if plan.HasConflicts() {
		printPlan(stdout, plan)
		return errDrift
	}
	if err := (driftline.TargetRepository{Root: opts.TargetDir}).Apply(plan); err != nil {
		return err
	}
	printPlan(stdout, plan)
	return nil
}
