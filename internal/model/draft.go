package model

// ChatDraft is a chat that could be started, of which nothing exists yet.
type ChatDraft struct {
	Agent  string // its name, "" for the default
	Folder string // "" for a scratch folder, which a start would make
	Model  string // the SavedModel.Value picked for it, "" for none
}

// DraftChoices are what a ChatDraft can start on, by what its agent has saved or
// told an awake chat in the folder, and what it would start on. Their zero value
// is an agent that can't say.
type DraftChoices struct {
	SavedModels

	Model, Effort DraftPick
}

// DraftPick is the value a draft is on, always one that is offered. Its zero
// value is that the user has to pick one, or that there is none to pick.
type DraftPick struct {
	Value string
	From  DraftSource
	// Missing is what was asked for or remembered and isn't among the choices,
	// so Value isn't it.
	Missing string
}

// DraftSource is whose choice a DraftPick is.
type DraftSource int

// The sources of a DraftPick.
const (
	DraftByNobody   DraftSource = iota
	DraftAsked                  // the draft names it
	DraftRemembered             // the user picked it last for this agent
	DraftDefault                // the only model, or the provider's own effort
)

// SavedModels are the models that an agent can start a chat on, as far as it
// has them saved or an awake chat was told them: reading them opens no session
// and asks no server.
type SavedModels struct {
	State     SavedState
	Providers []string     // in the agent's order, with those that have no model
	Models    []SavedModel // in their providers' order, each once
	// Partial says that some couldn't be read, so one that isn't in Models may
	// be offered all the same.
	Partial bool
}

// SavedState is whether an agent's models are known without a session.
type SavedState int

// The states of SavedModels.
const (
	SavedUnsupported SavedState = iota // the agent can't say, or not now, or doesn't run here
	SavedNeedsSetup                    // no provider, or none with a model
	SavedKnown
)

// SavedModel is one model of one provider.
type SavedModel struct {
	Value string // what picks it: the model in ChatRecord.Picks and ChatStart
	// ID is the provider's own, which may have slashes. Both are "" for one
	// that a chat was told, as its Value can't be told apart.
	Provider, ID string
	Name         string // the ID, or the Value, when it has no other
	// Description, Group and Default are ConfigValue's, for one that a chat
	// was told.
	Description, Group string
	Default            bool
	Efforts            EffortsKnown
	// Effort is the option a chat on it would have, on its default, "" when
	// that isn't known; its ID is "" unless there are efforts to pick from.
	Effort ConfigOption
}

// EffortsKnown is what is known of the efforts a model takes.
type EffortsKnown int

// What is known of a model's efforts.
const (
	EffortsUnknown     EffortsKnown = iota // nobody has named any
	EffortsNone                            // it takes none
	EffortsUnconfirmed                     // most others take them, or a chat on it lists some, which may be a guess
	EffortsConfirmed
)
