// Command media-preview estimates one or more local supplier configurations.
// It neither connects to a gateway nor accepts a destination or credentials.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/Wei-Shaw/sub2api/internal/pkg/monomedia"
)

type preview struct {
	Selection monomedia.Selection `json:"selection"`
	Enabled   bool                `json:"enabled"`
	Fen       int                 `json:"estimated_fen,omitempty"`
	Draft     json.RawMessage     `json:"text_template,omitempty"`
	Reason    string              `json:"reason,omitempty"`
}

func run(in io.Reader, out io.Writer) error {
	dec := json.NewDecoder(in)
	dec.DisallowUnknownFields()
	enc := json.NewEncoder(out)
	for {
		var s monomedia.Selection
		if err := dec.Decode(&s); err == io.EOF {
			return nil
		} else if err != nil {
			return err
		}
		result := preview{Selection: s}
		var err error
		result.Fen, err = monomedia.EstimateFen(s)
		if err == nil {
			result.Draft, err = monomedia.TextDraft(s, "{{prompt}}")
		}
		if err != nil {
			result.Reason = err.Error()
		} else {
			result.Reason = "offline only; verify delivery, billing and approval"
		}
		if err := enc.Encode(result); err != nil {
			return err
		}
	}
}
func main() {
	if err := run(os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
