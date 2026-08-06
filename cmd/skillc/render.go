package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/kpi-studio/skillc/internal/config"
	"github.com/kpi-studio/skillc/internal/render"
	"github.com/kpi-studio/skillc/internal/skill"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

var (
	defaultParamsPath = filepath.Join(".claude", "skill-params.yaml")
	defaultOutDir     = filepath.Join(".claude", "skills")
)

func newRenderCmd() *cobra.Command {
	var paramsPath, outDir, templatesDir string

	cmd := &cobra.Command{
		Use:   "render <template>",
		Short: "Instantiate a skill template into a resolved SKILL.md",
		Long: "Render resolves a template's declared params from the project values file\n" +
			"(falling back to the defaults in its frontmatter) and writes the result to\n" +
			"<out>/<template-name>/SKILL.md.\n\n" +
			"<template> is a bare name looked up under --templates, or a path if it\n" +
			"contains a separator: `skillc render hello` or `skillc render ./drafts/hello`.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			dir, name, err := resolveTemplate(args[0], templatesDir)
			if err != nil {
				return err
			}
			out, err := renderTemplate(dir, name, paramsPath, outDir, cmd.Flags().Changed("params"))
			if err != nil {
				return err
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), out)
			return err
		},
	}

	cmd.Flags().StringVar(&templatesDir, "templates", defaultTemplatesDir(),
		"directory a bare template name is looked up in (defaults to ~/.claude/skill-templates)")
	cmd.Flags().StringVar(&paramsPath, "params", defaultParamsPath, "project values file")
	cmd.Flags().StringVar(&outDir, "out", defaultOutDir, "directory to write the rendered skill into")
	return cmd
}

// renderTemplate does the whole render, returning the path it wrote.
func renderTemplate(templateDir, name, paramsPath, outDir string, paramsExplicit bool) (string, error) {
	doc, err := skill.ParseFile(filepath.Join(templateDir, skillFile))
	if err != nil {
		return "", err
	}

	values, err := loadValues(paramsPath, name, paramsExplicit)
	if err != nil {
		return "", err
	}

	rendered, err := render.Render(doc, name, values)
	if err != nil {
		return "", fmt.Errorf("%s: %w", filepath.Join(templateDir, skillFile), err)
	}

	destDir := filepath.Join(outDir, name)
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return "", err
	}
	dest := filepath.Join(destDir, skillFile)
	if err := os.WriteFile(dest, rendered, 0o644); err != nil {
		return "", err
	}
	return dest, nil
}

// loadValues reads the values for one skill. A missing values file is only an
// error when the user pointed at it explicitly; otherwise the defaults in the
// frontmatter stand on their own.
func loadValues(path, name string, explicit bool) (map[string]*yaml.Node, error) {
	file, err := config.Load(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) && !explicit {
			return nil, nil
		}
		return nil, err
	}
	values, _ := file.Values(name)
	return values, nil
}
