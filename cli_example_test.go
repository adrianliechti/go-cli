package cli_test

import (
	"encoding/csv"
	"fmt"
	"strings"

	"github.com/adrianliechti/go-cli"
)

// csvList accepts a CSV record on each occurrence of a flag.
type csvList []string

func (v *csvList) String() string { return strings.Join(*v, ",") }

func (v *csvList) Set(s string) error {
	if s == "" {
		return nil
	}
	fields, err := csv.NewReader(strings.NewReader(s)).Read()
	if err != nil {
		return err
	}
	*v = append(*v, fields...)
	return nil
}

func ExampleOption_Lookup() {
	platforms := cli.Option[csvList]{Name: "platform"}
	build := cli.Command{Name: "build", Flags: []cli.Flag{platforms}}
	cmd, err := build.Parse([]string{"--platform=", `--platform="linux/arm64",linux/amd64`, "--platform=linux/arm/v7"})
	if err != nil {
		fmt.Println(err)
		return
	}
	if values, ok := platforms.Lookup(cmd); ok {
		for _, value := range values {
			fmt.Println(value)
		}
	}
	// Output:
	// linux/arm64
	// linux/amd64
	// linux/arm/v7
}
