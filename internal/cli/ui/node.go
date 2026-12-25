package ui

import (
	"fmt"
	"net"
	"strconv"
	"strings"

	"github.com/raiashpanda007/orbit/internal/types"
)

// statusOrder is the order statuses are counted in.
var statusOrder = []types.STATUS{types.ONLINE, types.NO_RESPONSE, types.OFFLINE, types.UNKNOWN}

// shortIDLength is the first block of a UUID; the full ID is in "nodes get" and JSON.
const shortIDLength = 8

// Master prints the master's details with a count of its nodes.
func (u *UI) Master(info types.STORE_INFO, nodes []types.NODE) error {
	if u.Format == FormatJSON {
		return u.printJSON(struct {
			types.STORE_INFO
			Nodes []types.NODE `json:"nodes"`
		}{info, orEmpty(nodes)})
	}
	return u.print(u.section("Master", [][]cell{
		textRow("Name", info.NAME),
		textRow("ID", info.ID),
		textRow("Port", strconv.Itoa(info.NETWORK_PORT)),
		textRow("Nodes", nodeCounts(nodes)),
	}))
}

// Nodes prints a table of nodes, or the empty message if there are none.
func (u *UI) Nodes(nodes []types.NODE, empty string) error {
	if u.Format == FormatJSON {
		return u.printJSON(orEmpty(nodes))
	}
	if len(nodes) == 0 {
		u.Info(empty)
		return nil
	}

	rows := [][]cell{textRow("ID", "NAME", "STATUS", "ADDRESS", "CPU", "MEMORY", "STORAGE")}
	for _, n := range nodes {
		rows = append(rows, []cell{
			text(shortID(n.ID)),
			text(n.NAME),
			statusCell(n.Status),
			text(address(n)),
			text(formatCPU(n.UsedCPU) + "/" + formatCPU(n.TotalCPU)),
			text(FormatSize(n.UsedMemory) + "/" + FormatSize(n.TotalMemory)),
			text(FormatSize(n.UsedStorage) + "/" + FormatSize(n.TotalStorage)),
		})
	}
	return u.print(u.columns("", rows) + "\n" + Count(len(nodes), "node") + "\n")
}

// Node prints one node in full.
func (u *UI) Node(n types.NODE) error {
	if u.Format == FormatJSON {
		return u.printJSON(n)
	}

	details := u.section("Node", [][]cell{
		textRow("Name", n.NAME),
		textRow("ID", n.ID),
		{text("Status"), statusCell(n.Status)},
		textRow("Address", address(n)),
		textRow("Metadata", metadataText(n)),
	})
	return u.print(details + "\n" + u.resources(n))
}

// Worker prints the worker on this machine and the master it is paired with.
func (u *UI) Worker(p types.NODE_STORE_PAYLOAD) error {
	if u.Format == FormatJSON {
		return u.printJSON(p)
	}

	n, m := p.Node, p.MasterInfo
	// The worker only knows a placeholder IP for itself, so only its port is shown.
	details := u.section("Worker", [][]cell{
		textRow("Name", n.NAME),
		textRow("ID", n.ID),
		textRow("Port", strconv.Itoa(n.PORT)),
		textRow("Metadata", metadataText(n)),
	})

	masterRows := [][]cell{textRow("Not paired yet")}
	if m.ID != "" {
		masterRows = [][]cell{
			textRow("Name", m.NAME),
			textRow("ID", m.ID),
			{text("Status"), statusCell(m.STATUS)},
			textRow("Address", net.JoinHostPort(m.IP, strconv.Itoa(m.NETWORK_PORT))),
		}
	}
	return u.print(details + "\n" + u.resources(n) + "\n" + u.section("Master", masterRows))
}

func (u *UI) resources(n types.NODE) string {
	return u.section("Resources", [][]cell{
		textRow("", "USED", "LIMIT", "CAPACITY"),
		textRow("CPU", formatCPU(n.UsedCPU), formatCPU(n.TotalCPU), formatCPU(n.CapacityCPU)),
		textRow("Memory", FormatSize(n.UsedMemory), FormatSize(n.TotalMemory), FormatSize(n.CapacityMemory)),
		textRow("Storage", FormatSize(n.UsedStorage), FormatSize(n.TotalStorage), FormatSize(n.CapacityStorage)),
	})
}

func metadataText(n types.NODE) string {
	if len(n.MetaData) == 0 {
		return "-"
	}
	return strings.Join(n.MetaData, ", ")
}

// Count writes "1 node", "2 nodes".
func Count(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return strconv.Itoa(n) + " " + noun + "s"
}

func statusCell(s types.STATUS) cell {
	switch s {
	case types.ONLINE:
		return cell{string(s), green}
	case types.NO_RESPONSE:
		return cell{string(s), yellow}
	case types.OFFLINE:
		return cell{string(s), red}
	}
	return cell{string(s), grey}
}

// nodeCounts writes "3 (2 ONLINE, 1 OFFLINE)", or "0".
func nodeCounts(nodes []types.NODE) string {
	counts := map[types.STATUS]int{}
	for _, n := range nodes {
		counts[n.Status]++
	}
	var parts []string
	for _, s := range statusOrder {
		if counts[s] > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", counts[s], s))
		}
	}
	if len(parts) == 0 {
		return strconv.Itoa(len(nodes))
	}
	return fmt.Sprintf("%d (%s)", len(nodes), strings.Join(parts, ", "))
}

func shortID(id string) string {
	return id[:min(len(id), shortIDLength)]
}

func address(n types.NODE) string {
	return net.JoinHostPort(n.IP, strconv.Itoa(n.PORT))
}

func formatCPU(cpu float64) string {
	return strconv.FormatFloat(cpu, 'f', -1, 64)
}

// orEmpty makes JSON print [] instead of null.
func orEmpty(nodes []types.NODE) []types.NODE {
	if nodes == nil {
		return []types.NODE{}
	}
	return nodes
}
