package checkpoint

import "time"

type Type string

const (
	BeforeTransition Type = "before_transition"
	AfterTransition  Type = "after_transition"
)

type Checkpoint struct {
	ID               string
	TaskID           string
	Type             Type
	State            string
	LastEventID      string
	LastSequenceNo   int                    // Monotonic sequence number for ordering verification
	FSMVersion       string                 // FSM definition version at checkpoint time
	PluginID         string                 // Plugin identity at checkpoint time
	PluginVersion    string                 // Plugin version at checkpoint time
	KnowledgeVersion string                 // Knowledge version at checkpoint time (L1 feature)
	ContextSnapshot  map[string]interface{} // Durable task context snapshot at checkpoint time
	PluginContext    map[string]interface{} // Plugin-specific context snapshot
	InvocationRefs   []string               // Invocation keys for in-flight operations at checkpoint
	Checksum         string                 // SHA-256 of serialized checkpoint payload for integrity
	CreatedBy        string                 // Actor that created the checkpoint
	CreatedAt        time.Time
}

func New(id string, taskID string, checkpointType Type, state string) Checkpoint {
	return Checkpoint{
		ID:            id,
		TaskID:        taskID,
		Type:          checkpointType,
		State:         state,
		InvocationRefs: []string{},
		CreatedAt:     time.Now().UTC(),
	}
}

func (c Checkpoint) WithLastEventID(eventID string) Checkpoint {
	c.LastEventID = eventID
	return c
}

func (c Checkpoint) WithLastSequenceNo(seq int) Checkpoint {
	c.LastSequenceNo = seq
	return c
}

func (c Checkpoint) WithFSMVersion(ver string) Checkpoint {
	c.FSMVersion = ver
	return c
}

func (c Checkpoint) WithPlugin(id, version string) Checkpoint {
	c.PluginID = id
	c.PluginVersion = version
	return c
}

func (c Checkpoint) WithPluginContext(ctx map[string]interface{}) Checkpoint {
	if ctx != nil {
		c.PluginContext = make(map[string]interface{}, len(ctx))
		for k, v := range ctx {
			c.PluginContext[k] = v
		}
	}
	return c
}

func (c Checkpoint) WithInvocationRefs(refs []string) Checkpoint {
	c.InvocationRefs = append([]string{}, refs...)
	return c
}

func (c Checkpoint) WithChecksum(checksum string) Checkpoint {
	c.Checksum = checksum
	return c
}

func (c Checkpoint) WithCreatedBy(actor string) Checkpoint {
	c.CreatedBy = actor
	return c
}
