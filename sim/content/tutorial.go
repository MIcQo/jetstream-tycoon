package content

// TutorialStep is one step of the tutorial (content/tutorial.yaml, VISION:
// tutorial). Texts are tutorial.<id>.title and tutorial.<id>.body. Highlight
// names a UI element (data-tutorial attribute). A step with a CompleteWhen
// expression ends by itself the first tick it holds; one without waits for
// the player's "next".
type TutorialStep struct {
	ID           string `json:"id"`
	Highlight    string `json:"highlight,omitempty"`
	CompleteWhen string `json:"completeWhen,omitempty"`
}
