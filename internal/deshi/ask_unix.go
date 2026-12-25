//go:build unix

package deshi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	acp "github.com/afrase/acp-go/unstable"
	harness "github.com/afrase/deshi"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/tools"
)

// askTool puts questions to the user on the card that every agent's stand on.
// The note on Nushi's tools says of an argument with fields of its own only
// that it is an object, so the description has its shape.
var askTool = harness.Tool{
	Name: questionTool,
	Description: "Asks the user one to four questions on one card and waits for the answers. Each question is {question, title?, several?, options?: {label, description?, preview?}[]}. " +
		"title names it in a word or two among several. several lets the user pick more than one. preview is Markdown that shows what a choice means: code, a layout, a picture by its path. " +
		"The user can always answer in their own words, and without options does. Put the option you recommend first and say why in its description. " +
		"Ask only what the user alone can decide, never what the code or a command can tell. " +
		`Example: {"questions":[{"question":"Which database?","options":[{"label":"Postgres","description":"Recommended: it is set up"},{"label":"SQLite"}]}]}`,
	Schema: tools.Schema(`"questions":{"type":"array","minItems":1,"maxItems":4,"items":{"type":"object","properties":{`+
		`"question":{"type":"string"},"title":{"type":"string"},"several":{"type":"boolean"},`+
		`"options":{"type":"array","items":{"type":"object","properties":{"label":{"type":"string"},"description":{"type":"string"},"preview":{"type":"string"}},`+
		`"required":["label"],"additionalProperties":false}}},"required":["question"],"additionalProperties":false}}`, "questions"),
	Asks: true,
}

const maxQuestions = 4 // on one card

// question is one of ask's, option one of its answers to pick from.
type question struct {
	Question string
	Title    string
	Several  bool
	Options  list[option]
}

type option struct{ Label, Description, Preview string }

// list is a list that a model may also write as its one element alone.
type list[T any] []T

func (l *list[T]) UnmarshalJSON(b []byte) error {
	if b[0] == '[' || b[0] == 'n' { // or null
		return strictly(b, (*[]T)(l))
	}
	*l = make([]T, 1)
	return strictly(b, &(*l)[0])
}

// UnmarshalJSON takes a plain text for a question without more.
func (q *question) UnmarshalJSON(b []byte) error {
	if b[0] == '"' {
		return json.Unmarshal(b, &q.Question)
	}
	type fields question
	return strictly(b, (*fields)(q))
}

// UnmarshalJSON takes a plain text for an option without more.
func (o *option) UnmarshalJSON(b []byte) error {
	if b[0] == '"' {
		return json.Unmarshal(b, &o.Label)
	}
	type fields option
	return strictly(b, (*fields)(o))
}

// strictly refuses fields that v doesn't have: what a model wrote and nobody
// showed the user would be lost without a word.
func strictly(b []byte, v any) error {
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	return d.Decode(v)
}

// question shows the card, waits, and gives the answers in words.
func (n nushi) question(ctx context.Context, _, _ string, arguments json.RawMessage) (string, error) {
	var call string
	select {
	case call = <-n.shown: // so that the card comes after what the model said before it
	case <-ctx.Done():
		return "", ctx.Err()
	}
	qs, err := questions(arguments)
	if err != nil {
		return "", err
	}
	a, err := n.ask(ctx, form(n.id, call, qs))
	switch {
	case err != nil:
		return "", err
	case a.Accept != nil:
		return answers(qs, a.Accept.Content), nil
	case a.Decline:
		return "The user declined to answer.", nil
	}
	<-ctx.Done() // it was taken back by a Stop or the chat's end, which comes here next
	return "", ctx.Err()
}

// questions reads ask's arguments. Its errors say what to mend.
func questions(arguments json.RawMessage) ([]question, error) {
	var in struct{ Questions list[question] }
	if err := strictly(arguments, &in); err != nil {
		return nil, fmt.Errorf("the questions can't be read (%w). Each is {question, title?, several?, options?: {label, description?, preview?}[]}", err)
	}
	if n := len(in.Questions); n == 0 || n > maxQuestions {
		return nil, fmt.Errorf("there are %d questions: ask one to %d at once", n, maxQuestions)
	}
	for i, q := range in.Questions {
		if strings.TrimSpace(q.Question) == "" {
			return nil, fmt.Errorf("question %d has no text", i+1)
		}
		labels := map[string]bool{}
		for _, o := range q.Options {
			switch {
			case strings.TrimSpace(o.Label) == "":
				return nil, fmt.Errorf("an option of %q has no label", q.Question)
			case labels[o.Label]:
				return nil, fmt.Errorf("two options of %q are named %q: the answer couldn't tell them apart", q.Question, o.Label)
			}
			labels[o.Label] = true
		}
		if len(in.Questions) > 1 && q.Title == "" {
			in.Questions[i].Title = "Question " + strconv.Itoa(i+1) // the card names it by this
		}
	}
	return in.Questions, nil
}

// field is the name of the field with question i's pick, or with its answer in
// the user's own words when it has no options. Else those have a field of
// their own, named with otherSuffix.
func field(i int) string { return "question_" + strconv.Itoa(i) }

// form is the card's, of the shape that Claude's questions have
// (claude-acp-go's questionForm). It names the row of the call it is for.
func form(id acp.SessionID, call string, qs []question) *acp.CreateElicitationRequest {
	message := "Please answer the following questions."
	if len(qs) == 1 {
		message = qs[0].Question
	}
	var fields acp.ElicitationProperties
	for i, q := range qs {
		about := q.Question
		if len(qs) == 1 {
			about = "" // the message says it
		}
		var options []acp.EnumOption
		for _, o := range q.Options {
			e := acp.EnumOption{Const: o.Label, Title: o.Label, Description: o.Description}
			if o.Preview != "" {
				e.Meta = model.PreviewMeta(o.Preview)
			}
			options = append(options, e)
		}
		schema := acp.ElicitationPropertySchema{String: &acp.StringPropertySchema{Title: q.Title, Description: about, OneOf: options}}
		if q.Several && len(options) > 0 {
			schema = acp.ElicitationPropertySchema{Array: &acp.MultiSelectPropertySchema{Title: q.Title, Description: about,
				Items: acp.MultiSelectItems{Titled: &acp.TitledMultiSelectItems{AnyOf: options}}}}
		}
		fields = append(fields, acp.ElicitationProperty{Name: field(i), Schema: schema})
		if len(options) > 0 {
			fields = append(fields, acp.ElicitationProperty{Name: field(i) + otherSuffix,
				Schema: acp.ElicitationPropertySchema{String: &acp.StringPropertySchema{Title: "Other"}}})
		}
	}
	return &acp.CreateElicitationRequest{Message: message, Form: &acp.ElicitationFormMode{SessionID: id, ToolCallID: acp.ToolCallID(call),
		RequestedSchema: acp.ElicitationSchema{Type: acp.ElicitationSchemaTypeObject, Properties: fields}}}
}

// answers are the card's as the model reads them, a line for each question.
// Beside one pick the user's own words are a note on it, as the card says
// (HarnessInfo.OtherNotes); beside several they are one more answer.
func answers(qs []question, content map[string]acp.ElicitationContentValue) string {
	var lines []string
	for i, q := range qs {
		picked := content[field(i)].StringArray
		if one := content[field(i)].String; one != nil {
			picked = []string{*one}
		}
		own := ""
		if v := content[field(i)+otherSuffix].String; v != nil {
			own = strings.TrimSpace(*v)
		}
		if len(q.Options) == 0 {
			picked, own = nil, strings.TrimSpace(strings.Join(picked, ""))
		}
		line := q.Question + " "
		switch {
		case len(picked) == 0 && own == "":
			line += "The user left this unanswered."
		case len(picked) == 0:
			line += "The user answered: " + own
		case own == "":
			line += "The user picked: " + strings.Join(picked, "; ")
		case q.Several:
			line += "The user picked: " + strings.Join(picked, "; ") + ". And in their own words: " + own
		default:
			line += "The user picked: " + picked[0] + ". Their note: " + own
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}
