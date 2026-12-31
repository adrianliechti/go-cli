package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/adrianliechti/go-cli"
	"github.com/adrianliechti/go-cli/termtext"
)

func main() {
	app := cli.Command{
		Usage:                 "Try the interactive prompts, spinner, and table",
		EnableShellCompletion: true,
		Flags: []cli.Flag{
			cli.BoolFlag{Name: "multi", Usage: "pick multiple favorite colors"},
			cli.BoolFlag{Name: "light", Aliases: []string{"l"}, Usage: "use the light theme"},
		},
		ValidateArgs: cli.ExactArgs(0),
		Action:       demo,
		Commands: []*cli.Command{{
			Name:         "tui",
			Usage:        "Read a Markdown file full screen",
			ArgsUsage:    "FILE",
			ValidateArgs: cli.ExactArgs(1),
			Action:       read,
		}},
	}
	if err := app.Run(context.Background(), os.Args); err != nil {
		cli.Fatal(err)
	}
}

func demo(_ context.Context, cmd *cli.Command) error {
	if cmd.Bool("light") {
		cli.SetLightTheme()
	}

	cli.Title("CLI Demo")
	fmt.Println()

	// Input demo
	name, err := cli.Input("What is your name?", "anonymous")
	if err != nil {
		return fmt.Errorf("input: %w", err)
	}

	// Select demo with filtering
	colors := []string{
		"Red",
		"Orange",
		"Yellow",
		"Green",
		"Cyan",
		"Blue",
		"Purple",
		"Pink",
		"Magenta",
		"White",
		"Black",
		"Gray",
	}

	var color string
	if cmd.Bool("multi") {
		_, picked, err := cli.MultiSelect("Pick your favorite colors", colors)
		if err != nil {
			return fmt.Errorf("multi-select: %w", err)
		}
		color = strings.Join(picked, ", ")
	} else {
		_, color, err = cli.Select("Pick your favorite color (type to filter):", colors)
		if err != nil {
			return fmt.Errorf("select: %w", err)
		}
	}

	// Confirm demo
	confirmed, err := cli.Confirm("Do you want to continue?", true)
	if err != nil {
		return fmt.Errorf("confirm: %w", err)
	}

	if !confirmed {
		cli.Warn("Cancelled by user")
		return nil
	}

	// Text demo
	description, err := cli.Text("Enter a description:", "")
	if err != nil {
		return fmt.Errorf("text: %w", err)
	}

	// File demo
	file, err := cli.File("Select a config file:", []string{".json", ".yaml", ".toml", ".yml"})
	if err != nil {
		if err == cli.ErrUserAborted {
			cli.Warn("File selection skipped")
			file = "(none)"
		} else {
			return fmt.Errorf("file: %w", err)
		}
	}

	fmt.Println()

	// Spinner demo
	err = cli.Run("Processing your data...", func() error {
		time.Sleep(2 * time.Second)
		return nil
	})
	if err != nil {
		return err
	}

	cli.Done("Processing complete")
	cli.Fields([][2]string{{"Name", name}, {"Color", color}})
	fmt.Println()

	// Table demo - Summary
	cli.Title("Summary")
	fmt.Println()

	headers := []string{"Field", "Value"}
	rows := [][]string{
		{"Name", name},
		{"Favorite Color", color},
		{"Description", termtext.Truncate(description, 40, "...")},
		{"Config File", file},
	}

	cli.Table(headers, rows)
	fmt.Println()

	cli.Info("Thank you for trying the CLI demo!")
	return nil
}
