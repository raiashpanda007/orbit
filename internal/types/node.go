package types

type NODE struct {
	ID       string   `json:"id"`
	NAME     string   `json:"name"`
	IP       string   `json:"ip"`
	PORT     int      `json:"port"`
	CPU      float32  `json:"cpu"`
	MEM      float32  `json:"memory"`
	STORAGE  float32  `json:"storage"`
	MetaData []string `json:"metadata,omitempty"`
}
