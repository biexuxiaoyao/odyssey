package checkpoint

import "time"

type Type string

const (
	BeforeTransition Type = "before_transition"
	AfterTransition  Type = "after_transition"
)

type Checkpoint struct {
	ID               string                 `json:"id"`
	TaskID           string                 `json:"taskId"`
	Type             Type                   `json:"type"`
	State            string                 `json:"state"`
	LastEventID      string                 `json:"lastEventId,omitempty"`
	LastSequenceNo   int                    `json:"lastSequenceNo,omitempty"`
	FSMVersion       string                 `json:"fsmVersion,omitempty"`
	PluginID         string                 `json:"pluginId,omitempty"`
	PluginVersion    string                 `json:"pluginVersion,omitempty"`
	KnowledgeVersion string                 `json:"knowledgeVersion,omitempty"`
	ContextSnapshot  map[string]interface{} `json:"contextSnapshot,omitempty"`
	PluginContext    map[string]interface{} `json:"pluginContext,omitempty"`
	InvocationRefs   []string               `json:"invocationRefs,omitempty"`
	Checksum         string                 `json:"checksum,omitempty"`
	CreatedBy        string                 `json:"createdBy,omitempty"`
	CreatedAt        time.Time              `json:"createdAt"`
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
