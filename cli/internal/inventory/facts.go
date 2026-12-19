// Package inventory represents sanitized machine observations.
package inventory

import (
	"encoding/json"
	"fmt"
	"time"
)

type Disk struct {
	Mount          string `json:"mount"`
	SizeBytes      int64  `json:"sizeBytes"`
	AvailableBytes int64  `json:"availableBytes"`
}
type Facts struct {
	Architecture           string            `json:"architecture"`
	CPUCores               int               `json:"cpuCores"`
	MemoryBytes            int64             `json:"memoryBytes"`
	AllocatableMilliCPU    *int64            `json:"allocatableMilliCPU,omitempty"`
	AllocatableMemoryBytes *int64            `json:"allocatableMemoryBytes,omitempty"`
	Disks                  []Disk            `json:"disks,omitempty"`
	Labels                 map[string]string `json:"labels,omitempty"`
	Taints                 []string          `json:"taints,omitempty"`
	ObservedAt             string            `json:"observedAt"`
	External               bool              `json:"external,omitempty"`
}

func Parse(b []byte) (Facts, error) {
	var f Facts
	if e := json.Unmarshal(b, &f); e != nil {
		return f, fmt.Errorf("invalid observation JSON")
	}
	t, e := time.Parse(time.RFC3339, f.ObservedAt)
	if e != nil || t.After(time.Now().Add(time.Minute)) {
		return f, fmt.Errorf("invalid observation time")
	}
	if !f.External && (f.CPUCores <= 0 || f.MemoryBytes <= 0 || f.Architecture == "") {
		return f, fmt.Errorf("physical CPU, memory and architecture are required")
	}
	if f.AllocatableMilliCPU != nil && *f.AllocatableMilliCPU <= 0 {
		return f, fmt.Errorf("invalid allocatable CPU")
	}
	if f.AllocatableMemoryBytes != nil && *f.AllocatableMemoryBytes <= 0 {
		return f, fmt.Errorf("invalid allocatable memory")
	}
	if !f.External && f.AllocatableMilliCPU != nil && *f.AllocatableMilliCPU > int64(f.CPUCores)*1000 {
		return f, fmt.Errorf("allocatable CPU exceeds physical CPU")
	}
	if !f.External && f.AllocatableMemoryBytes != nil && *f.AllocatableMemoryBytes > f.MemoryBytes {
		return f, fmt.Errorf("allocatable memory exceeds physical memory")
	}
	for _, d := range f.Disks {
		if d.Mount == "" || d.SizeBytes < 0 || d.AvailableBytes < 0 || d.AvailableBytes > d.SizeBytes {
			return f, fmt.Errorf("invalid disk observation")
		}
	}
	return f, nil
}
func (f Facts) Stale(now time.Time) bool {
	t, e := time.Parse(time.RFC3339, f.ObservedAt)
	return e != nil || now.Sub(t) > 24*time.Hour || t.After(now.Add(time.Minute))
}
