package adapters

import (
	"net/http"
	"time"

	"github.com/devansh/internpilot/internal/domain"
)

// Registry maps ATS types to their JobSourceAdapter implementations.
type Registry struct {
	adapters map[domain.ATSType]domain.JobSourceAdapter
}

// NewDefaultRegistry creates a Registry pre-populated with Greenhouse, Lever, Ashby, and Generic adapters.
func NewDefaultRegistry(client *http.Client) *Registry {
	if client == nil {
		client = NewHTTPClient(20 * time.Second)
	}
	r := &Registry{adapters: make(map[domain.ATSType]domain.JobSourceAdapter)}
	r.Register(NewGreenhouseAdapter("", client))
	r.Register(NewLeverAdapter("", client))
	r.Register(NewAshbyAdapter("", client))
	r.Register(NewGenericCareersAdapter(client))
	return r
}

// Register registers or overrides an adapter for its ATSType.
func (r *Registry) Register(adapter domain.JobSourceAdapter) {
	if adapter != nil {
		r.adapters[adapter.Type()] = adapter
	}
}

// Get retrieves the JobSourceAdapter for atsType.
func (r *Registry) Get(atsType domain.ATSType) (domain.JobSourceAdapter, bool) {
	a, ok := r.adapters[atsType]
	return a, ok
}
