package model

type OperationJob struct {
	ID             string  `json:"id"`
	ServerID       string  `json:"serverId"`
	Kind           string  `json:"kind"`
	Plugin         *string `json:"plugin"`
	ResourceName   string  `json:"resourceName"`
	Status         string  `json:"status"`
	Phase          string  `json:"phase"`
	Logs           string  `json:"logs"`
	Error          *string `json:"error"`
	RedirectTo     string  `json:"redirectTo"`
	CreatedBy      *string `json:"createdBy"`
	CreatedAt      string  `json:"createdAt"`
	UpdatedAt      string  `json:"updatedAt"`
	FinishedAt     *string `json:"finishedAt"`
	Live           bool    `json:"live"`
	SuccessMessage string  `json:"successMessage"`
}
