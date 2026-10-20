package ssh

type ExecResult struct {
	Ok         bool   `json:"ok"`
	ExitCode   *int   `json:"exitCode"`
	Stdout     string `json:"stdout"`
	Stderr     string `json:"stderr"`
	TimedOut   bool   `json:"timedOut"`
	Truncated  bool   `json:"truncated"`
	DurationMs int64  `json:"durationMs"`
}
type StreamChunk struct {
	Stream string `json:"stream"`
	Data   string `json:"data"`
}
type StreamEnd struct {
	ExitCode *int   `json:"exitCode"`
	Reason   string `json:"reason"`
	Error    string `json:"error,omitempty"`
}
type StreamHandlers struct {
	OnData func(StreamChunk)
	OnEnd  func(StreamEnd)
}
type StreamHandle interface{ Close() }

type Target struct {
	Host              string
	Port              int
	Username          string
	Password          string `json:"-"`
	PrivateKey        string `json:"-"`
	Passphrase        string `json:"-"`
	DetectCommandMode bool
	// Identity invalidates a pooled transport when its execution configuration changes.
	Identity string
}

type CommandMode string

const (
	ShellMode CommandMode = "shell"
	DokkuMode CommandMode = "dokku"
)

// PrepareCommand runs after leasing a session, using that transport's detected mode.
type PrepareCommand func(CommandMode) (string, error)
