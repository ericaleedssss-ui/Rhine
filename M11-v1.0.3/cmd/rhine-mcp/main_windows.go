package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"netease-music-mygo/internal/automationpipe"
)

type appAction struct {
	Action     string   `json:"action" jsonschema:"An action listed by app_session"`
	Window     string   `json:"window,omitempty" jsonschema:"main (default), mini, or lyrics"`
	Page       string   `json:"page,omitempty"`
	ID         int64    `json:"id,omitempty"`
	Query      string   `json:"query,omitempty"`
	PositionMS *int64   `json:"position_ms,omitempty"`
	Volume     *float64 `json:"volume,omitempty"`
	Enabled    *bool    `json:"enabled,omitempty"`
	Focus      bool     `json:"focus,omitempty"`
	Index      *int           `json:"index,omitempty"`
	Width      int            `json:"width,omitempty"`
	Height     int            `json:"height,omitempty"`
	Args       map[string]any `json:"args,omitempty" jsonschema:"Extra action arguments such as limit, shuffle, or mode"`
}

type windowInput struct {
	Window string `json:"window,omitempty" jsonschema:"main (default), mini, or lyrics"`
}

type inputRequest struct {
	windowInput
	UI mygo.AutomationInput `json:"input"`
}

type inspectRequest struct {
	windowInput
	Query  string `json:"query,omitempty" jsonschema:"Filter by control role, label or value"`
	Offset int    `json:"offset,omitempty"`
	Limit  int    `json:"limit,omitempty" jsonschema:"Maximum controls to return; defaults to 80"`
}

type request struct {
	appAction
	UI *mygo.AutomationInput `json:"ui,omitempty"`
}

type response struct {
	Error    string                 `json:"error,omitempty"`
	Protocol int                    `json:"protocol,omitempty"`
	App      json.RawMessage        `json:"app,omitempty"`
	State    json.RawMessage        `json:"state,omitempty"`
	UI       *mygo.AutomationResult `json:"ui,omitempty"`
	PNG      []byte                 `json:"png,omitempty"`
}

func invoke(ctx context.Context, req request) (response, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	conn, err := automationpipe.Dial(ctx)
	if err != nil {
		return response{}, fmt.Errorf("connect to a running Rhine-M11: %w", err)
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	if err := json.NewEncoder(conn).Encode(req); err != nil {
		return response{}, err
	}
	var out response
	if err := json.NewDecoder(io.LimitReader(conn, 24*1024*1024)).Decode(&out); err != nil {
		return response{}, err
	}
	if out.Error != "" {
		return response{}, errors.New(out.Error)
	}
	return out, nil
}

func appState(ctx context.Context, action appAction) (*mcp.CallToolResult, json.RawMessage, error) {
	out, err := invoke(ctx, request{appAction: action})
	return nil, out.State, err
}

func server() *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "rhine-mcp", Version: "1.4.1"}, &mcp.ServerOptions{
		Instructions: "Operate the running Rhine music player on this Windows account. Inspection, input and capture are confined to Rhine windows, including its hidden or minimized windows. Use app_session to discover commands. Confirm the user's intent before changing playback, recording audio or modifying their account.",
	})
	mcp.AddTool(s, &mcp.Tool{Name: "app_session", Description: "Identify the running Rhine instance and list its actions and pages."},
		func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, json.RawMessage, error) {
			out, err := invoke(ctx, request{appAction: appAction{Action: "hello"}})
			return nil, out.App, err
		})
	mcp.AddTool(s, &mcp.Tool{Name: "app_state", Description: "Read the current page, queue, playback, volume and window state."},
		func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, json.RawMessage, error) {
			return appState(ctx, appAction{Action: "state"})
		})
	mcp.AddTool(s, &mcp.Tool{Name: "app_action", Description: "Run a playback, navigation or window action listed by app_session."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in appAction) (*mcp.CallToolResult, json.RawMessage, error) {
			switch in.Action {
			case "", "hello", "state", "ui", "capture":
				return nil, nil, errors.New("use an action from app_session")
			}
			return appState(ctx, in)
		})
	mcp.AddTool(s, &mcp.Tool{Name: "ui_inspect", Description: "Read the accessibility controls in a Rhine window, including their IDs, bounds and available actions."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in inspectRequest) (*mcp.CallToolResult, mygo.AutomationResult, error) {
			if in.Offset < 0 || in.Limit < 0 || in.Limit > 180 {
				return nil, mygo.AutomationResult{}, errors.New("offset must be nonnegative and limit at most 180")
			}
			if in.Limit == 0 {
				in.Limit = 80
			}
			out, err := invoke(ctx, request{appAction: appAction{Action: "ui", Window: in.Window}, UI: &mygo.AutomationInput{Action: "inspect"}})
			if err != nil {
				return nil, mygo.AutomationResult{}, err
			}
			if out.UI == nil {
				return nil, mygo.AutomationResult{}, errors.New("Rhine did not return a control tree")
			}
			// Keep the parent indices tied to the unfiltered accessibility tree.
			query := strings.ToLower(strings.TrimSpace(in.Query))
			var nodes []mygo.AutomationNode
			for _, node := range out.UI.Nodes {
				if strings.Contains(strings.ToLower(node.Role+" "+node.Label+" "+node.Value+" "+node.Description), query) {
					nodes = append(nodes, node)
				}
			}
			start := min(in.Offset, len(nodes))
			out.UI.Nodes = nodes[start:min(start+in.Limit, len(nodes))]
			return nil, *out.UI, nil
		})
	mcp.AddTool(s, &mcp.Tool{Name: "ui_input", Description: "Send pointer, touch, keyboard or accessibility input to a Rhine window without moving the physical pointer. Use ui_inspect for the element ID or window coordinates."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in inputRequest) (*mcp.CallToolResult, json.RawMessage, error) {
			if in.UI.Action == "" || in.UI.Action == "inspect" {
				return nil, nil, errors.New("provide an input action")
			}
			out, err := invoke(ctx, request{appAction: appAction{Action: "ui", Window: in.Window}, UI: &in.UI})
			return nil, out.State, err
		})
	mcp.AddTool(s, &mcp.Tool{Name: "ui_capture", Description: "Take a PNG screenshot of a Rhine window. The image is returned directly to the MCP client."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in windowInput) (*mcp.CallToolResult, struct{}, error) {
			out, err := invoke(ctx, request{appAction: appAction{Action: "capture", Window: in.Window}})
			if err != nil {
				return nil, struct{}{}, err
			}
			return &mcp.CallToolResult{Content: []mcp.Content{
				&mcp.ImageContent{MIMEType: "image/png", Data: out.PNG},
			}}, struct{}{}, nil
		})
	return s
}

func main() {
	if err := server().Run(context.Background(), &mcp.StdioTransport{}); err != nil {
		log.Fatal(err)
	}
}
