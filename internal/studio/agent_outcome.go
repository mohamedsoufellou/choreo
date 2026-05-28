package studio

type agentImageBlock struct {
	MediaType string `json:"mediaType"`
	Data      string `json:"data"`
}

type agentToolOutcome struct {
	Result any
	Images []agentImageBlock
}
