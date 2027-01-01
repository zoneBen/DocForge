// Package idgen generates snowflake IDs for API responses and audit records.
package idgen

import (
	"fmt"
	"time"

	"github.com/bwmarrin/snowflake"
)

// Generator wraps a snowflake node.
type Generator struct {
	node *snowflake.Node
}

// New creates a generator for node 0..1023.
func New(node int64) (*Generator, error) {
	if node < 0 || node > 1023 {
		return nil, fmt.Errorf("idgen node must be between 0 and 1023")
	}
	n, err := snowflake.NewNode(node)
	if err != nil {
		return nil, err
	}
	return &Generator{node: n}, nil
}

// Next returns the next int64 ID.
func (g *Generator) Next() int64 { return g.node.Generate().Int64() }

// NextString returns the next ID as string.
func (g *Generator) NextString() string { return g.node.Generate().String() }

// NextTime returns the next ID and the timestamp embedded in it.
func (g *Generator) NextTime() (int64, time.Time) {
	id := g.node.Generate()
	return id.Int64(), time.UnixMilli(id.Time()).UTC()
}
