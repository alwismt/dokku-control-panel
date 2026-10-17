package executor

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
type RequestMeta struct{ RequestID, Actor, ServerID string }
type Binary string

const (
	BinaryDokku  Binary = "dokku"
	BinaryDocker Binary = "docker"
	BinarySS     Binary = "ss"
)
