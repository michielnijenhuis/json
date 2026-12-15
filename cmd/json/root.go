package main

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/michielnijenhuis/cli"
	"github.com/michielnijenhuis/json"
)

var Version = "1.3.0"

var RootCmd = &cli.Command{
	Name:        "json",
	Description: "Interactive JSON Viewer for reading and searching JSON data",
	Version:     Version,
	AutoExit:    true,
	Help:        strings.Join(json.HelpLines(), "\n"),
	NativeFlags: []string{"ansi"},
	Flags: []cli.Flag{
		&cli.BoolFlag{
			Name:        "no-interaction",
			Description: "Disable interactive mode",
			Shortcuts:   []string{"n"},
		},
		&cli.StringFlag{
			Name:        "indent",
			Description: "Indentation level for JSON output",
			Value:       fmt.Sprintf("%d", json.DefaultIndent),
			Validator:   cli.IsPositiveInt,
			Env:         "JSON_INDENT",
		},
		&cli.StringFlag{
			Name:        "truncate",
			Shortcuts:   []string{"t"},
			Description: "Truncate width for string values",
			Value:       fmt.Sprintf("%d", json.DefaultTruncateWidth),
			Validator:   cli.IsPositiveInt,
			Env:         "JSON_TRUNCATE",
		},
		&cli.StringFlag{
			Name:        "scroll-off",
			Shortcuts:   []string{"s"},
			Description: "Scroll off in interactive mode",
			Validator:   cli.IsPositiveInt,
			Env:         "JSON_SCROLL_OFF",
		},
		&cli.BoolFlag{
			Name:        "line-numbers",
			Shortcuts:   []string{"l"},
			Description: "Enable line numbers",
			Env:         "JSON_LINE_NUMBERS",
		},
		&cli.BoolFlag{
			Name:        "relative-line-numbers",
			Shortcuts:   []string{"r"},
			Description: "Enable relative line numbers",
			Env:         "JSON_RELATIVE_LINE_NUMBERS",
		},
	},
	Arguments: []cli.Arg{
		&cli.StringArg{
			Name:        "json",
			Description: "JSON input, either a file path or raw JSON string",
			Required:    true,
		},
		&cli.StringArg{
			Name:        "query",
			Description: "Query path using dot notation with '*' wildcards and '[regex]' segments",
			Required:    false,
		},
	},
	RunE: func(args []string, ctx *cli.CommandCtx) error {
		var data []byte
		var err error

		input := ctx.IO.String("json")
		if err = cli.IsFile(input); err == nil {
			data, err = os.ReadFile(input)
			if err != nil {
				return err
			}
		} else {
			data = []byte(input)
		}

		opts := json.Options{
			Indent:              ctx.IO.Int("indent"),
			Interactive:         !ctx.IO.Bool("no-interaction"),
			TruncateWidth:       ctx.IO.Int("truncate"),
			ScrollOff:           ctx.IO.Int("scroll-off"),
			Output:              ctx.IO.Output.Stream,
			LineNumbers:         ctx.IO.Bool("line-numbers"),
			RelativeLineNumbers: ctx.IO.Bool("relative-line-numbers"),
			Query:               ctx.IO.String("query"),
			Ansi:                ctx.IO.IsDecorated(),
		}

		if err = json.Run(context.Background(), data, opts); err != nil {
			return err
		}

		return nil
	},
}
