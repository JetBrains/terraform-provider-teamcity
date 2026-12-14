package client

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"terraform-provider-teamcity/models"
)

type ContextParams struct {
	Params []models.Property `json:"versionedSettingsContextParameter"`
}

func (c *Client) SetContextParams(project string, params map[string]string) (map[string]string, error) {
	keys := make([]string, 0, len(params))
	for k := range params {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	body := ContextParams{
		Params: make([]models.Property, 0, len(keys)),
	}
	for _, k := range keys {
		body.Params = append(body.Params, models.Property{
			Name:  k,
			Value: params[k],
		})
	}
	rb, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}

	var actual ContextParams
	endpoint := fmt.Sprintf("/projects/id:%s/versionedSettings/contextParameters", project)
	if err := c.PutRequest(endpoint, bytes.NewReader(rb), &actual); err != nil {
		return nil, err
	}

	m := make(map[string]string, len(actual.Params))
	for _, param := range actual.Params {
		m[param.Name] = param.Value
	}

	return m, nil
}

func (c *Client) GetContextParams(project string) (map[string]string, error) {
	var actual ContextParams
	endpoint := fmt.Sprintf("/projects/id:%s/versionedSettings/contextParameters", project)
	err := c.GetRequest(endpoint, "", &actual)
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	m := make(map[string]string, len(actual.Params))
	for _, param := range actual.Params {
		m[param.Name] = param.Value
	}

	return m, nil
}
