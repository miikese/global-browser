package worker

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/runtime"
)

func TestCompatibilityDiagnosticsExcludeWebsiteContentsAndAreBounded(t *testing.T) {
	c := &chromium{}
	c.event(&runtime.EventExceptionThrown{ExceptionDetails: &runtime.ExceptionDetails{Text: "password=private-cookie-token"}})
	c.event(&network.EventResponseReceived{Type: network.ResourceTypeXHR, Response: &network.Response{Status: 403, URL: "https://example.com/private?password=private-cookie-token", Headers: network.Headers{"Set-Cookie": "private-cookie-token"}}})
	data, err := json.Marshal(c.state)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "private-cookie-token") || strings.Contains(string(data), "example.com") {
		t.Fatal("site contents leaked into diagnostics")
	}
	if len(c.state.Diagnostics) != 2 {
		t.Fatal("missing exception or HTTP classification")
	}
	for i := 0; i < 40; i++ {
		c.diagnostic("SITE_HTTP_ERROR", "Fetch", 400+i)
	}
	if len(c.state.Diagnostics) != 20 {
		t.Fatal("diagnostics are not bounded")
	}
	last := c.state.Diagnostics[19]
	c.diagnostic(last.Category, last.Resource, last.Status)
	if len(c.state.Diagnostics) != 20 {
		t.Fatal(fmt.Sprint("duplicate summaries accumulated"))
	}
}
