package core

import "time"

// Event is an event of the serve API's /api/v1/events (the spec's Event), written once:
// D is what its data is to whoever has it (any for serve, which sends it,
// json.RawMessage for core/remote, which reads it by topic).
type Event[D any] struct {
	Seq     uint64    `json:"seq"`
	Time    time.Time `json:"time"`
	Topic   string    `json:"topic"`
	Kind    string    `json:"kind"`
	Message string    `json:"message,omitempty"`
	// Data is the topic's object: a watch.LiveEvent, a Job, an apiv1.Op, a LogEntry.
	Data D `json:"data,omitempty"`
}
