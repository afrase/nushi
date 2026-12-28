package model

// Connection is a model server that the agent Deshi works with, and how it
// is reached. What of it is a secret is never here: HasKey only says that
// the system's key store has a key for its address.
type Connection struct {
	Name    string // letters, digits, dots, dashes and underscores; it can't change
	API     string // that the user chose for all its models: "responses", "messages" or "chat"; "": the one that works is found for each
	BaseURL string // where the APIs' paths begin
	KeyEnv  string // the environment variable that has the key, in place of the key store
	HasKey  bool   // read only
	Headers bool   // it sends headers of its own, which only its file has; read only
	Typed   []TypedModel
	// ModelsURL is where a test asks for its models first, Models how many a
	// chat can pick from, the typed ones too, and Listed those that the server
	// gave. All are read only.
	ModelsURL string
	Models    int
	Listed    []ListedModel
	ChatGPT   *ChatGPT // it uses the user's ChatGPT plan in place of a key; read only
}

// ChatGPT is who is signed in for a connection that uses a ChatGPT plan.
type ChatGPT struct {
	SignedIn bool
	Email    string // of the account, also after a sign-out; "" if it isn't known
	NoPlan   bool   // the user signed in last without allowing the use of the plan
	// UsagePage is where the user sees and limits what is taken of the plan.
	UsagePage string
}

// ListedModel is a model that a connection's server listed, by its name there.
type ListedModel struct{ ID, Name string }

// TypedModel is what the user says of one model, which the server may not
// list: its window and its longest reply in tokens, 0 for not known, and the API
// to ask it over, as Connection's, "" for the connection's.
type TypedModel struct {
	ID             string
	Window, Output int64
	API            string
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
