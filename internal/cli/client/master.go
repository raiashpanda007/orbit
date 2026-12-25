package client

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/raiashpanda007/orbit/internal/types"
)

// NodeNotFoundError: the master has no node with this ID.
type NodeNotFoundError struct{ ID string }

func (e *NodeNotFoundError) Error() string { return fmt.Sprintf("node %q not found", e.ID) }

// ErrDeleteNotConfirmed: the node is gone from the master, but its worker couldn't be stopped.
var ErrDeleteNotConfirmed = errors.New("node removed from the master, but its worker couldn't be stopped")

// NodeUpdate is a node edit: a field left nil isn't sent, so it stays as it is.
type NodeUpdate struct {
	Name         *string  `json:"name,omitempty"`
	TotalCPU     *float64 `json:"totalCPU,omitempty"`
	TotalMemory  *uint64  `json:"totalMemory,omitempty"`
	TotalStorage *uint64  `json:"totalStorage,omitempty"`
	Metadata     []string `json:"metadata,omitzero"` // empty but not nil clears it
}

// Master returns the master's own details and its nodes.
func (c *Client) Master(ctx context.Context) (types.STORE_INFO, []types.NODE, error) {
	var info types.STORE_INFO
	if err := c.do(ctx, request{method: http.MethodGet, path: "/master", timeout: requestTimeout}, &info); err != nil {
		return types.STORE_INFO{}, nil, err
	}

	// The nodes come as a JSON string inside the store's payload.
	var payload types.MASTER_STORE_PAYLOAD
	if info.PAYLOAD != "" {
		if err := json.Unmarshal([]byte(info.PAYLOAD), &payload); err != nil {
			return types.STORE_INFO{}, nil, fmt.Errorf("decode the master's nodes: %w", err)
		}
	}
	info.PAYLOAD = ""
	return info, payload.Nodes, nil
}

// Nodes returns every node the master has saved.
func (c *Client) Nodes(ctx context.Context) ([]types.NODE, error) {
	var payload types.MASTER_STORE_PAYLOAD
	err := c.do(ctx, request{method: http.MethodGet, path: "/nodes", timeout: requestTimeout}, &payload)
	return payload.Nodes, err
}

// Node returns one node; id can be the start of the node's ID.
func (c *Client) Node(ctx context.Context, id string) (types.NODE, error) {
	id, err := c.fullNodeID(ctx, id)
	if err != nil {
		return types.NODE{}, err
	}
	var node types.NODE
	err = c.do(ctx, request{method: http.MethodGet, path: nodePath(id), timeout: requestTimeout}, &node)
	return node, nodeError(id, err)
}

// UpdateNode edits a node on the master and its worker, and returns the saved node.
// id can be the start of the node's ID.
func (c *Client) UpdateNode(ctx context.Context, id string, update NodeUpdate) (types.NODE, error) {
	id, err := c.fullNodeID(ctx, id)
	if err != nil {
		return types.NODE{}, err
	}
	var node types.NODE
	err = c.do(ctx, request{method: http.MethodPut, path: nodePath(id), body: update, timeout: requestTimeout}, &node)
	return node, nodeError(id, err)
}

// DeleteNode makes a node's worker wipe its data and stop.
// id can be the start of the node's ID.
func (c *Client) DeleteNode(ctx context.Context, id string) error {
	id, err := c.fullNodeID(ctx, id)
	if err != nil {
		return err
	}
	err = c.do(ctx, request{method: http.MethodDelete, path: nodePath(id), timeout: requestTimeout}, nil)
	if apiErr, ok := errors.AsType[*APIError](err); ok && apiErr.Status == http.StatusPartialContent {
		return ErrDeleteNotConfirmed
	}
	return nodeError(id, err)
}

// KillNode makes a node's worker stop. Its data stays, so it rejoins when started again.
// id can be the start of the node's ID.
func (c *Client) KillNode(ctx context.Context, id string) error {
	id, err := c.fullNodeID(ctx, id)
	if err != nil {
		return err
	}
	path := "/nodes/" + url.PathEscape(id) + "/kill?id=" + url.QueryEscape(id)
	err = c.do(ctx, request{method: http.MethodPost, path: path, timeout: requestTimeout}, nil)
	return nodeError(id, err)
}

// DiscoverNodes makes the master look for workers and returns only the new ones.
func (c *Client) DiscoverNodes(ctx context.Context) ([]types.NODE, error) {
	var nodes []types.NODE
	if err := c.do(ctx, request{method: http.MethodPost, path: "/nodes/", timeout: discoverTimeout}, &nodes); err != nil {
		return nil, err
	}
	// The master returns them in random order.
	slices.SortFunc(nodes, func(a, b types.NODE) int { return cmp.Compare(a.NAME, b.NAME) })
	return nodes, nil
}

// fullNodeID finds the one node whose ID starts with id, because the master only knows full IDs.
func (c *Client) fullNodeID(ctx context.Context, id string) (string, error) {
	nodes, err := c.Nodes(ctx)
	if err != nil {
		return "", err
	}
	var matches []string
	for _, n := range nodes {
		// An old store can hold the same node twice; that's still one match.
		if strings.HasPrefix(n.ID, strings.ToLower(id)) && !slices.Contains(matches, n.ID) {
			matches = append(matches, n.ID)
		}
	}
	switch len(matches) {
	case 0:
		return "", &NodeNotFoundError{ID: id}
	case 1:
		return matches[0], nil
	}
	return "", fmt.Errorf("node id %q matches %d nodes, give more characters: %s", id, len(matches), strings.Join(matches, ", "))
}

// nodePath sends the ID in the path and as ?id=, which is what the master reads today.
func nodePath(id string) string {
	return "/nodes/" + url.PathEscape(id) + "?id=" + url.QueryEscape(id)
}

func nodeError(id string, err error) error {
	if apiErr, ok := errors.AsType[*APIError](err); ok && apiErr.Status == http.StatusNotFound {
		return &NodeNotFoundError{ID: id}
	}
	return err
}
