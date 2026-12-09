package types

type NODE struct {
	ID           string   `json:"id"`
	NAME         string   `json:"name"`
	IP           string   `json:"ip"`
	PORT         int      `json:"port"`
	TotalCPU     float64  `json:"totalCPU"`
	UsedCPU      float64  `json:"usedCPU"`
	TotalMemory  uint64   `json:"totalMemory"`
	UsedMemory   uint64   `json:"usedMemory"`
	TotalStorage uint64   `json:"totalStorage"`
	UsedStorage  uint64   `json:"usedStorage"`
	MetaData     []string `json:"metadata,omitempty"`
	Status       STATUS   `json:"status"`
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
