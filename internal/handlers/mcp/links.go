package mcp

import "github.com/techorionai/constellation-platform-go/mcpserver"

// LinkTemplates returns the link templates of the service. The base URL is the
// public base URL of the config. The ticket page and the customer page of the
// web UI are at these URLs.
func LinkTemplates(baseURL string) mcpserver.LinkTemplateSet {
	return mcpserver.LinkTemplateSet{
		App:     AppKey,
		BaseURL: baseURL,
		Templates: []mcpserver.LinkTemplate{
			{ResourceType: "ticket", Template: "{base_url}/tickets/{id}", Description: "A ticket of the helpdesk."},
			{ResourceType: "customer", Template: "{base_url}/customers/{id}", Description: "A customer of the helpdesk."},
		},
	}
}
