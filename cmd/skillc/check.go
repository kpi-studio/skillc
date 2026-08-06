package main

import (
	"path/filepath"

	"github.com/kpi-studio/skillc/internal/check"
	"github.com/kpi-studio/skillc/internal/skill"
	"github.com/spf13/cobra"
)

func newCheckCmd() *cobra.Command {
	var paramsPath, templatesDir string
	var strict, asJSON bool

	cmd := &cobra.Command{
		Use:   "check <template>",
		Short: "Validate a skill template and its project values without generating anything",
		Long: "Check reports every problem it finds in one pass: values of the wrong type,\n" +
			"required params nothing supplies, placeholders no param backs, params nothing\n" +
			"uses, and placeholders left over in an already-generated skill.\n\n" +
			"<template> is a bare name looked up under --templates, or a path if it\n" +
			"contains a separator — which is how you check a generated skill:\n" +
			"`skillc check .claude/skills/hello`.\n\n" +
			"Exit codes: 0 clean, 1 errors, 2 warnings under --strict.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			dir, name, err := resolveTemplate(args[0], templatesDir)
			if err != nil {
				return err
			}
			skillPath := filepath.Join(dir, skillFile)

			doc, err := skill.ParseFile(skillPath)
			if err != nil {
				return err
			}
			values, err := loadValues(paramsPath, name, cmd.Flags().Changed("params"))
			if err != nil {
				return err
			}

			report := check.Run(check.Input{
				SkillPath:  skillPath,
				Doc:        doc,
				Values:     values,
				ValuesPath: paramsPath,
			})

			write := report.WriteText
			if asJSON {
				write = report.WriteJSON
			}
			if err := write(cmd.OutOrStdout()); err != nil {
				return err
			}

			switch {
			case report.Errors > 0:
				return &exitError{code: 1}
			case strict && report.Warnings > 0:
				return &exitError{code: 2}
			}
			return nil
		},
	}

	cmd.Flags().StringVar(&templatesDir, "templates", defaultTemplatesDir(),
		"directory a bare template name is looked up in (defaults to ~/.claude/skill-templates)")
	cmd.Flags().StringVar(&paramsPath, "params", defaultParamsPath, "project values file")
	cmd.Flags().BoolVar(&strict, "strict", false, "exit 2 when there are warnings")
	cmd.Flags().BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable text")
	return cmd
}
