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
	Status       string   `json:"status"`
}
