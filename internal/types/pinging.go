package types

type OPS string

const (
	CREATE OPS = "create"
	UPDATE OPS = "update"
	DELETE OPS = "delete"
)

type PingChannelType struct {
	ID        string `json:"id"`
	IP        string `json:"ip"`
	PORT      int    `json:"port"`
	ROLE      string `json:"role"`
	NAME      string `json:"name"`
	OPERATION OPS    `json:"operations"`
}

func (r *PingChannelType) AddMessageInPingChannel(chn chan PingChannelType) {
	pingChan := PingChannelType{
		IP:        r.IP,
		ROLE:      r.ROLE,
		NAME:      r.NAME,
		OPERATION: r.OPERATION,
		PORT:      r.PORT,
	}
	chn <- pingChan
}

type OutputPingChannel struct {
	ID     string `json:"id"`
	IP     string `json:"ip"`
	STATUS bool   `json:"status"`
	NAME   string `json:"name"`
	PORT   int    `json:"port"`
}
