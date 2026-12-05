package content

// Milestone is a one-off achievement (content/milestones.yaml): reached the
// first day its condition holds for the player, with an optional reward.
// Its texts are milestones.<id>.title and milestones.<id>.body.
type Milestone struct {
	ID        string       `json:"id"`
	Condition string       `json:"condition"` // an expression over the player airline
	Reward    []ActionSpec `json:"reward,omitempty"`
}
