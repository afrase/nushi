//go:build unix

package deshi

import (
	"fmt"
	"strings"

	harness "github.com/afrase/deshi"

	"github.com/afrase/nushi/internal/mdwrite"
	"github.com/afrase/nushi/internal/toolcall"
)

// The library says what a call wrote, why it went wrong and which files it
// gave, each on its own. CommandResult.Text is the model's: what the user
// reads of a call is worded here.

// notShown stands where the library left out some of a long output.
const notShown = "… (some output not shown) …"

// written is what a call wrote. Between two parts some is left out: whole
// lines after a line break, else some of a line.
func written(b harness.CommandResult) string {
	var out strings.Builder
	for i, part := range b.Written {
		if i > 0 {
			out.WriteString(notShown)
			if before := b.Written[i-1]; before == "" || strings.HasSuffix(before, "\n") {
				out.WriteString("\n")
			}
		}
		out.WriteString(part)
	}
	return out.String()
}

// fenced is an output in a code fence; nothing for a blank one.
func fenced(out string) string {
	if strings.TrimSpace(out) == "" {
		return ""
	}
	return toolcall.Fence(out)
}

// outcome says how a call went, unless it simply ended or runs on.
func outcome(b harness.CommandResult) string {
	reason := mdwrite.Escape(b.Reason)
	var how string
	switch b.How {
	case "stopped":
		how = "Stopped"
	case "not run":
		how = "Not run"
	case "unknown":
		how = "Outcome unknown"
	default:
		if b.Exit != nil && *b.Exit != 0 { // the reason is none for the exit code
			return paragraphs(fmt.Sprintf("Exit code %d", *b.Exit), sentence(reason))
		}
		return sentence(reason)
	}
	if reason != "" {
		how += ": " + reason
	}
	return how
}

// unseen names the files a tool gave that the model wasn't shown.
func unseen(files []string) string {
	if len(files) == 0 {
		return ""
	}
	names := make([]string, len(files))
	for i, file := range files {
		names[i] = mdwrite.Code(file)
	}
	return "Not shown to the agent: " + strings.Join(names, ", ")
}

// paragraphs joins those that say something.
func paragraphs(texts ...string) string {
	var said []string
	for _, text := range texts {
		if text != "" {
			said = append(said, text)
		}
	}
	return strings.Join(said, "\n\n")
}
