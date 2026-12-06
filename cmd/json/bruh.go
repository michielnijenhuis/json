package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/michielnijenhuis/json"
)

func _main() {
	tokens := os.Args

	info, err := os.Stdin.Stat()
	if err == nil && info.Mode()&os.ModeCharDevice == 0 {
		input, _ := io.ReadAll(os.Stdin)
		inputStr := strings.TrimSpace(string(input))

		if inputStr != "" {
			tokens = append(tokens, inputStr)
		}
	}

	str := ""

	if len(tokens) < 2 {
		fmt.Println("Please provide a JSON string")
		return
	}

	str = tokens[1]
	if str == "" {
		fmt.Println("Please provide a JSON string")
		return
	}

	data := []byte(str)

	opts := json.Options{
		Indent:        json.DefaultIndent,
		Interactive:   true,
		TruncateWidth: json.DefaultTruncateWidth,
		ScrollOff:     10,
		Output:        os.Stdout,
	}

	if err := json.Run(context.Background(), data, opts); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}
