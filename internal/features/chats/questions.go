package chats

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
)

// createElicitation shows the agent's form as a question and waits for the
// user's answer.
func (c *chat) createElicitation(ctx context.Context, req *acp.CreateElicitationRequest) (*acp.CreateElicitationResponse, error) {
	if req.Form == nil {
		return nil, fmt.Errorf("unsupported elicitation mode %q", req.Mode)
	}
	fields, err := formFields(&req.Form.RequestedSchema)
	if err != nil {
		return nil, err
	}
	for i := 1; i < len(fields); i++ {
		if isOther(fields[i], fields[i-1], c.kind.OtherSuffix) {
			fields[i].OtherFor = fields[i-1].ID
			fields[i].Note = c.kind.OtherNotes.On(fields[i-1].Type)
			fields[i].Replaces = c.kind.OtherNotes.Replaces(fields[i-1].Type)
		}
	}
	answer := make(chan []model.Field, 1)
	c.mu.Lock()
	question := model.Item{Kind: model.Question, Status: "pending", Text: req.Message, Fields: fields}
	if call := c.itemLocked(string(req.Form.ToolCallID)); call != nil && c.kind.QuestionTool != "" && cmp.Or(call.MCPTool, call.Tool) == c.kind.QuestionTool {
		question.QuestionCall = call.ID
	}
	id := c.addLocked(question)
	c.questions[id] = answer
	c.statusChangedLocked()
	if c.kind.SteerAtOnce {
		c.callBackLocked()
		c.deliverLocked() // a message that waits with an option change says something already
	}
	c.mu.Unlock()

	var answered []model.Field
	var ok bool
	select {
	case answered, ok = <-answer:
	case <-ctx.Done():
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.questions, id)
	c.statusChangedLocked()
	status := "answered"
	switch {
	case !ok:
		status = "cancelled"
	case answered == nil:
		status = "declined"
	}
	if it := c.itemLocked(id); it != nil { // nil once rewound or reloaded past
		it.Status = status
		if ok && answered != nil {
			it.Fields = answered
		}
		c.publishLocked(*it)
	}
	switch status {
	case "cancelled":
		return &acp.CreateElicitationResponse{Cancel: true}, nil
	case "declined":
		return &acp.CreateElicitationResponse{Decline: true}, nil
	}
	content, err := formContent(answered)
	if err != nil {
		return nil, err
	}
	return &acp.CreateElicitationResponse{Accept: &acp.ElicitationAcceptAction{Content: content}}, nil
}

// AnswerQuestion sends the user's answer to a pending question: values by
// field id, or nil to decline it.
func (s *Service) AnswerQuestion(chatID, itemID string, values map[string][]string) error {
	c, err := s.reopened(chatID)
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	answer, it := c.questions[itemID], c.itemLocked(itemID)
	if answer == nil || it == nil {
		return fmt.Errorf("no pending question %q", itemID)
	}
	var fields []model.Field // nil declines
	if values != nil {
		// Never nil, even for a form without fields (a plain "Go ahead?").
		fields = append([]model.Field{}, it.Fields...)
		for i := range fields {
			fields[i].Values = values[fields[i].ID]
			if err := check(fields[i]); err != nil {
				return err
			}
		}
	}
	delete(c.questions, itemID)
	answer <- fields
	return nil
}

func check(f model.Field) error {
	switch {
	case f.Required && len(f.Values) == 0:
		return fmt.Errorf("%q needs an answer", f.Title)
	case len(f.Values) > 1 && f.Type != model.Choices:
		return fmt.Errorf("%q takes one answer", f.Title)
	}
	for _, v := range f.Values {
		if (f.Type == model.Choice || f.Type == model.Choices) &&
			!slices.ContainsFunc(f.Options, func(o model.Option) bool { return o.ID == v }) {
			return fmt.Errorf("%q has no option %q", f.Title, v)
		}
	}
	_, err := formContent([]model.Field{f}) // a number, integer or yes/no that reads as one
	return err
}

// formFields reads the form's properties, in their order.
func formFields(schema *acp.ElicitationSchema) ([]model.Field, error) {
	var fields []model.Field
	for _, prop := range schema.Properties {
		id, p := prop.Name, prop.Schema
		f := model.Field{ID: id, Required: slices.Contains(schema.Required, id)}
		switch {
		case p.String != nil:
			f.Title, f.Description, f.Type = p.String.Title, p.String.Description, model.Text
			f.Options = enumOptions(p.String.OneOf, p.String.Enum)
			if f.Options != nil {
				f.Type = model.Choice
			}
		case p.Array != nil:
			f.Title, f.Description, f.Type = p.Array.Title, p.Array.Description, model.Choices
			if it := p.Array.Items; it.String != nil {
				f.Options = enumOptions(nil, it.String.Enum)
			} else if it.Titled != nil {
				f.Options = enumOptions(it.Titled.AnyOf, nil)
			}
		case p.Number != nil:
			f.Title, f.Description, f.Type = p.Number.Title, p.Number.Description, model.Number
		case p.Integer != nil:
			f.Title, f.Description, f.Type = p.Integer.Title, p.Integer.Description, model.Integer
		case p.Boolean != nil:
			f.Title, f.Description, f.Type = p.Boolean.Title, p.Boolean.Description, model.Boolean
		default:
			return nil, fmt.Errorf("elicitation field %q has unsupported type %q", id, p.Type)
		}
		fields = append(fields, f)
	}
	return fields, nil
}

func enumOptions(titled []acp.EnumOption, plain []string) []model.Option {
	var out []model.Option
	for _, o := range titled {
		out = append(out, model.Option{ID: o.Const, Name: o.Title, Description: o.Description, Preview: model.OptionPreview(o.Meta)})
	}
	for _, v := range plain {
		out = append(out, model.Option{ID: v, Name: v})
	}
	return out
}

// formContent is the answered fields as the form's content; unanswered
// fields are left out.
func formContent(fields []model.Field) (map[string]acp.ElicitationContentValue, error) {
	content := map[string]acp.ElicitationContentValue{}
	for _, f := range fields {
		if len(f.Values) == 0 {
			continue
		}
		v := f.Values[0]
		var val acp.ElicitationContentValue
		var err error
		switch f.Type {
		case model.Choices:
			val.StringArray = f.Values
		case model.Number:
			var n float64
			n, err = strconv.ParseFloat(v, 64)
			val.Number = &n
		case model.Integer:
			var i int64
			i, err = strconv.ParseInt(v, 10, 64)
			val.Integer = &i
		case model.Boolean:
			var b bool
			b, err = strconv.ParseBool(v)
			val.Boolean = &b
		default:
			val.String = &v
		}
		if err != nil {
			return nil, fmt.Errorf("%q: %w", f.Title, err)
		}
		content[f.ID] = val
	}
	return content, nil
}

// isOther says field is the free-text "Other" answer of the question
// before it, by the agent's suffix (HarnessInfo.OtherSuffix): named for
// that question, which has choices, with none of its own. Its name is
// exactly that, or that and digits: Codex's Go agent numbers a note whose
// name a question took (`q0_note1`). Not any field after a question, nor
// one whose name only starts so (`plan_customer_id`): an MCP server's form
// reaches the same path.
func isOther(field, before model.Field, suffix string) bool {
	if suffix == "" || len(field.Options) > 0 || len(before.Options) == 0 {
		return false
	}
	tail, ok := strings.CutPrefix(field.ID, before.ID+suffix)
	return ok && strings.Trim(tail, "0123456789") == ""
}
