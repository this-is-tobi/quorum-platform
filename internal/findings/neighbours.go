package findings

import "github.com/this-is-tobi/quorum-platform/internal/store/db"

// Neighbours is where a finding stands in the list a queue's filter and sort say, which the finding's page reads
// to go to the finding before it and the finding after it.
type Neighbours struct {
	Previous *int `json:"previous,omitempty" doc:"The finding before this one in the list; absent at its start."`
	Next     *int `json:"next,omitempty" doc:"The finding after it; absent at its end."`
	Position *int `json:"position,omitempty" doc:"Its place in the list from 1; absent when the filter no longer lists it."`
	Total    int  `json:"total" doc:"The list's length: the filter's shown."`
}

// neighboursOf reads what the queue's counts say of a finding's place. The query answers 0 for what is absent: no
// finding is numbered 0, and no place is.
func neighboursOf(c db.QueueCountsRow) Neighbours {
	return Neighbours{Previous: present(c.Previous), Next: present(c.Next), Position: present(c.Position), Total: int(c.Shown)}
}

func present(n int32) *int {
	if n == 0 {
		return nil
	}
	v := int(n)
	return &v
}
