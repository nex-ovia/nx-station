package dashboard

import (
	"errors"
	"net/http"
	"slices"
)

// Station is one Remote Control server nx-station manages.
type Station struct {
	Spec    string `json:"spec"` // "root" or "root/repo"
	State   string `json:"state"`
	Running bool   `json:"running"`
	Trusted bool   `json:"trusted"`
}

func (c Config) stations(w http.ResponseWriter, _ *http.Request) {
	all, err := c.Stations()
	reply(w, map[string]any{"stations": all}, err)
}

// station starts or stops a listed station; no other spec reaches nx-station.
func (c Config) station(w http.ResponseWriter, r *http.Request) {
	q, err := decode(w, r)
	if err != nil {
		reply(w, nil, err)
		return
	}
	all, err := c.Stations()
	if err != nil {
		reply(w, nil, err)
		return
	}
	if !slices.ContainsFunc(all, func(s Station) bool { return s.Spec == q.Spec }) {
		reply(w, nil, errors.New("unknown station"))
		return
	}
	msg, err := c.StationAct(q.Spec, q.Start)
	reply(w, map[string]string{"message": msg}, err)
}
