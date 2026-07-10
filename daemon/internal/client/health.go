package client

import (
	"net/http"
	"strings"
)

type Health struct {
	Service string `json:"service"`
	Status  string `json:"status"`
}

func GetHealth(endpoint string, token string) (Health, error) {
	request, err := http.NewRequest(http.MethodGet, strings.TrimRight(endpoint, "/")+"/health", nil)
	if err != nil {
		return Health{}, err
	}
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}

	var health Health
	if err := doJSON(request, http.StatusOK, &health); err != nil {
		return Health{}, err
	}

	return health, nil
}
