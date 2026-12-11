// Package comments carries the shared flat/threaded comment form view models.
package comments

import (
	"fmt"
	"unicode/utf8"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"

	"github.com/podhmo/go-classic-mpa-sample/support/inputlimits"
	"github.com/podhmo/go-classic-mpa-sample/support/layout"
	"github.com/podhmo/go-classic-mpa-sample/support/uimessages"
)

type Input struct {
	Body     string `json:"body"`
	DraftKey string `json:"draft_key"`

	lang string
}

func NewInput(lang string) Input {
	return Input{lang: lang}
}

func (f *Input) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Body,
			rule.Required.Message(uimessages.MessageText(f.lang, "BodyRequired")),
			rule.Max(inputlimits.MaxBodyRunes).Message(fmt.Sprintf(uimessages.MessageText(f.lang, "ErrTooLong"), uimessages.FieldLabel(f.lang, "body"), inputlimits.MaxBodyRunes)),
		),
	)
}

type EditInput struct {
	Body     string `json:"body"`
	Version  int64  `json:"version"`
	DraftKey string `json:"draft_key"`

	lang string
}

func NewEditInput(lang string) EditInput {
	return EditInput{lang: lang}
}

func (f *EditInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Body,
			rule.Required.Message(uimessages.MessageText(f.lang, "BodyRequired")),
			rule.Max(inputlimits.MaxBodyRunes).Message(fmt.Sprintf(uimessages.MessageText(f.lang, "ErrTooLong"), uimessages.FieldLabel(f.lang, "body"), inputlimits.MaxBodyRunes)),
		),
	)
}

type EditPage struct {
	layout.Base
	Heading   string
	Action    string
	CancelURL string
	Body      string
	Version   int64
}

type DeletePage struct {
	layout.Base
	Heading   string
	Preview   string
	Action    string
	CancelURL string
}

func Excerpt(s string) string {
	const max = 80
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	r := []rune(s)
	return string(r[:max]) + "…"
}
