package model

// Connection is a model server that the agent Deshi works with, and how it
// is reached. What of it is a secret is never here: HasKey only says that
// the system's key store has a key for its address.
type Connection struct {
	Name    string // letters, digits, dots, dashes and underscores; it can't change
	API     string // the API it speaks: "messages"
	BaseURL string // "": the API's own vendor
	KeyEnv  string // the environment variable that has the key, in place of the key store
	HasKey  bool   // read only
	Headers bool   // it sends headers of its own, which only its file has; read only
	Typed   []TypedModel
	// ModelsURL is where a test asks for its models, and Models how many a
	// chat can pick from, the typed ones too. Both are read only.
	ModelsURL string
	Models    int
}

// TypedModel is a model whose id the user typed, for a server that doesn't
// list it, with its window and its longest reply in tokens; 0: not known.
type TypedModel struct {
	ID             string
	Window, Output int64
}

// ConnectionTest is how asking a connection's server for its models went.
type ConnectionTest struct {
	Models  int    // that a chat can pick from now, the typed ones too
	Problem string // why the server gave none, in plain words; "": it worked
	NoList  bool   // the server answered, but has nothing at the list's address
	Failure ConnectionFailure
}

// ConnectionFailure is what kind of Problem a ConnectionTest found; "": none.
type ConnectionFailure string

// The kinds of ConnectionFailure.
const (
	FailedNoKey       ConnectionFailure = "no_key"      // there is none to send, so nothing was sent
	FailedKeyRefused  ConnectionFailure = "key_refused" // the server doesn't take it
	FailedUnreachable ConnectionFailure = "unreachable" // no answer, or a certificate that is no good
	FailedBusy        ConnectionFailure = "busy"        // too many requests, or the server is overloaded or failed: it may pass
	FailedOtherwise   ConnectionFailure = "failed"      // waiting doesn't mend it
)
