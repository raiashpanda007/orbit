package types

type NODE struct {
	ID              string   `json:"id"`
	NAME            string   `json:"name"`
	IP              string   `json:"ip"`
	PORT            int      `json:"port"`
	CapacityCPU     float64  `json:"capacityCPU"`
	TotalCPU        float64  `json:"totalCPU"`
	UsedCPU         float64  `json:"usedCPU"`
	CapacityMemory  uint64   `json:"capacityMemory"`
	TotalMemory     uint64   `json:"totalMemory"`
	UsedMemory      uint64   `json:"usedMemory"`
	CapacityStorage uint64   `json:"capacityStorage"`
	TotalStorage    uint64   `json:"totalStorage"`
	UsedStorage     uint64   `json:"usedStorage"`
	MetaData        []string `json:"metadata,omitempty"`
	Status          STATUS   `json:"status"`
}

// NODE_UPDATE is what the master sends a worker after a CLI edit: only the fields the CLI can change.
type NODE_UPDATE struct {
	NAME         string   `json:"name"`
	TotalCPU     float64  `json:"totalCPU"`
	TotalMemory  uint64   `json:"totalMemory"`
	TotalStorage uint64   `json:"totalStorage"`
	MetaData     []string `json:"metadata"`
}

// UpdatePayload picks the CLI-editable fields out of the node.
func (n NODE) UpdatePayload() NODE_UPDATE {
	return NODE_UPDATE{
		NAME:         n.NAME,
		TotalCPU:     n.TotalCPU,
		TotalMemory:  n.TotalMemory,
		TotalStorage: n.TotalStorage,
		MetaData:     n.MetaData,
	}
}

// ApplyTo copies the update onto node (worker side); status, IP, port, capacity and used stay as they are.
func (u NODE_UPDATE) ApplyTo(node *NODE) {
	node.NAME = u.NAME
	node.TotalCPU = u.TotalCPU
	node.TotalMemory = u.TotalMemory
	node.TotalStorage = u.TotalStorage
	node.MetaData = u.MetaData
}

type STATUS string

const (
	ONLINE      STATUS = "ONLINE"
	NO_RESPONSE STATUS = "NO_RESP"
	OFFLINE     STATUS = "OFFLINE"
	UNKNOWN     STATUS = "UNKNOWN" // not checked yet (pinger start, or just restarted)
)

// IsValid reports whether s is one of the known statuses.
func (s STATUS) IsValid() bool {
	switch s {
	case ONLINE, NO_RESPONSE, OFFLINE, UNKNOWN:
		return true
	}
	return false
}
