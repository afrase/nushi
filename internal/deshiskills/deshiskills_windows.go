package deshiskills

import (
	"context"

	"github.com/afrase/nushi/internal/model"
)

// List says why there are none here.
func (d Deshi) List(context.Context, string) (model.Skills, error) {
	why := d.Host.Ready().Error()
	return model.Skills{NoSkills: why, NoSwitch: why}, nil
}

func (d Deshi) SetSkillOn(context.Context, string, string, string, bool) error { return d.Host.Ready() }
