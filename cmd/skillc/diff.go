package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/kpi-studio/skillc/internal/config"
	"github.com/kpi-studio/skillc/internal/diff"
	"github.com/spf13/cobra"
)

// defaultTemplatesDir is where skill templates live: under the user's home, not
// in the project. A template is written once and shared by every project on the
// machine — only the instances and the values that produced them are per
// project. It falls back to a project-relative path on the rare system with no
// resolvable home directory.
func defaultTemplatesDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(".claude", "skill-templates")
	}
	return filepath.Join(home, ".claude", "skill-templates")
}

func newDiffCmd() *cobra.Command {
	var templatesDir, paramsPath string
	var instancePatterns []string
	var show, asJSON bool

	cmd := &cobra.Command{
		Use:   "diff",
		Short: "Report which generated skills are behind their template or edited by hand",
		Long: "Diff reads the provenance header of every generated skill, compares it with the\n" +
			"current template, and re-renders to see whether the file on disk still matches.\n\n" +
			"States: up-to-date, stale (the template moved on), dirty (the generated file was\n" +
			"edited by hand), orphan (the template is gone).\n\n" +
			"Exits 1 when anything is stale, dirty or unevaluable, so it can gate CI.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			var instances []string
			for _, pattern := range instancePatterns {
				found, err := diff.FindInstances(pattern)
				if err != nil {
					return err
				}
				instances = append(instances, found...)
			}

			values, err := loadValuesFile(paramsPath, cmd.Flags().Changed("params"))
			if err != nil {
				return err
			}

			report := diff.Run(diff.Options{
				TemplatesDir: templatesDir,
				Instances:    instances,
				Values:       values,
				Show:         show,
			})

			write := report.WriteText
			if asJSON {
				write = report.WriteJSON
			}
			if err := write(cmd.OutOrStdout()); err != nil {
				return err
			}
			if report.Failed() {
				return &exitError{code: 1}
			}
			return nil
		},
	}

	cmd.Flags().StringVar(&templatesDir, "templates", defaultTemplatesDir(),
		"directory holding the skill templates (defaults to ~/.claude/skill-templates)")
	cmd.Flags().StringSliceVar(&instancePatterns, "instances", []string{defaultOutDir},
		"directories or globs holding the generated skills (repeatable)")
	cmd.Flags().StringVar(&paramsPath, "params", defaultParamsPath, "project values file")
	cmd.Flags().BoolVar(&show, "show", false, "include a unified diff for every instance that is not up to date")
	cmd.Flags().BoolVar(&asJSON, "json", false, "emit JSON instead of a table")
	return cmd
}

// loadValuesFile reads the whole project values file. As with render, a missing
// file only matters when the user named it explicitly.
func loadValuesFile(path string, explicit bool) (*config.File, error) {
	file, err := config.Load(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) && !explicit {
			return nil, nil
		}
		return nil, err
	}
	return file, nil
}
