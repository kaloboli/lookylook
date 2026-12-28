package hub

type ClaudeModel struct {
	ID   string  `json:"id"`
	Name string  `json:"name"`
	Note string  `json:"note"`
	In   float64 `json:"in"` // dollars per million tokens
	Out  float64 `json:"out"`
}

var Models = []ClaudeModel{
	{"claude-sonnet-5-6", "Sonnet 5.6", "a good balance", 2, 10},
	{"claude-opus-5-6", "Opus 5.6", "most thorough", 4, 20},
	{"claude-haiku-5-5", "Haiku 5.5", "cheapest", .10, .50},
}

func ModelOf(id string) ClaudeModel {
	for _, m := range Models {
		if m.ID == id {
			return m
		}
	}
	return Models[0]
}
