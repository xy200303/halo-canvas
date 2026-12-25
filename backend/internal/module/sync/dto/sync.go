package dto

type SyncProjectRequest struct {
	ID        string         `json:"id"`
	Title     string         `json:"title"`
	NodeCount int            `json:"node_count"`
	Version   int            `json:"version"`
	SizeBytes int64          `json:"size_bytes"`
	GraphJSON map[string]any `json:"graph_json"`
}

type DeleteProjectResponse struct {
	Deleted bool `json:"deleted"`
}
