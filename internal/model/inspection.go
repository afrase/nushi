package model

// InspectionQuery identifies a snapshot of a session. A nonzero Section
// requests only one page of its text, never the full session.
type InspectionQuery struct {
	Capabilities bool
	At           int64
	Section      int32
	Offset       int64
}

// Inspection is an agent's view of retained context and session spending.
type Inspection struct {
	Capabilities                  *Capabilities
	Activity                      Activity
	At, Tokens, Window, CompactAt int64
	Sections                      []ContextSection
	Compactions                   []ContextChange
	Total                         SessionSpend
	Turns                         []TurnSpend
	Providers                     map[string]SessionSpend
	Text                          string
	NextOffset                    int64
}

// ContextSection identifies one part by position in the snapshot.
type ContextSection struct {
	Kind, Source, Title string
	Tokens, Record      int64
	HasContent          bool
}

// ContextChange is the record that replaced earlier context.
type ContextChange struct{ Record, Before, After int64 }

// SessionSpend separates USD estimates and charges. Reasoning counts
// toward output. Unpriced includes requests with no usage.
type SessionSpend struct {
	Input, Output, CacheRead, CacheWrite, Reasoning int64
	Reported, Estimated                             float64
	Requests, Missing, Unpriced, EstimatedRequests  int64
	ModelMS, ShellMS, MCPMS                         int64
}

// TurnSpend includes all attempts, even after a rewind.
type TurnSpend struct {
	Turn, StartedMS, ElapsedMS           int64
	Connection, Model, Cause, How, Title string
	Rewound                              bool
	Total                                SessionSpend
	Attempts                             []RequestSpend
}

// RequestSpend describes a single model request, including a failed one.
type RequestSpend struct {
	Request, Bytes               int64
	Purpose, Status, PriceSource string
	Retry, Rewound               bool
	Total                        SessionSpend
}

// Spending covers all the saved sessions of one harness.
type Spending struct {
	Activity           Activity
	Total              SessionSpend
	Folders, Providers map[string]SessionSpend
}
