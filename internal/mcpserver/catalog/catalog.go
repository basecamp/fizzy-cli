// Package catalog builds the Fizzy MCP tool catalog `fizzy mcp` serves from
// the operation catalog fizzy-sdk embeds (github.com/basecamp/fizzy-sdk/go/pkg/fizzy/catalog).
//
// The SDK's catalog is generated from the same Smithy model the SDK's
// clients are, so every served operation's method, path, parameters, body
// schema and effect traits (destructive, open-world, untrusted content) come
// from the spec rather than a hand-kept table. This package adds only what
// the SDK cannot know (domains.go): which operations the CLI serves, the
// domain each is grouped in, its snake_case action name, and a one-line
// summary where the spec has no description to take one from.
//
// The rendering contract — tool description, input schema, the describe
// payload — matches what the toolkit's catalog package generates, so the
// wire surface stays consistent with the other Basecamp MCP servers.
package catalog

import (
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/basecamp/mcp/gateway"
)

// Param is one path or query parameter of an operation, as callers name it.
type Param struct {
	Name        string         `json:"name"`
	In          string         `json:"in"` // "path" or "query"
	Required    bool           `json:"required,omitempty"`
	Description string         `json:"description,omitempty"`
	Schema      map[string]any `json:"schema"`
}

// Operation is one Fizzy API endpoint exposed as a gateway action:
// everything a gateway tool needs to list, describe, and dispatch it.
type Operation struct {
	Action string `json:"action"`
	// OperationID names the SDK catalog operation this action serves.
	OperationID string `json:"operation_id"`
	Method      string `json:"method"`
	// Path is the SDK catalog's path without its "/{accountId}" prefix,
	// which the account-scoped client supplies; {name} tokens match path
	// Params.
	Path     string `json:"path"`
	Summary  string `json:"summary"`
	Doc      string `json:"doc,omitempty"`
	ReadOnly bool   `json:"readonly"`
	// Idempotent marks operations safe to repeat: every read, plus the
	// writes the model declares @idempotent.
	Idempotent bool `json:"idempotent"`
	// Destructive marks operations that can remove a record, an attachment
	// or someone's access with no way back (the model's @fizzyDestructive).
	Destructive bool `json:"destructive"`
	// OpenWorld marks operations that create or change a destination
	// outside Fizzy that account content is sent to (@fizzyOpenWorld).
	OpenWorld bool `json:"open_world"`
	// UntrustedContent marks operations whose response can carry text
	// written by someone other than the caller (@fizzyUntrustedContent).
	UntrustedContent bool `json:"untrusted_content"`
	// Paginated marks endpoints that page via the Link header; responses
	// carry next_page when more results exist, fetched by passing page.
	Paginated bool    `json:"paginated,omitempty"`
	Params    []Param `json:"params,omitempty"`
	// Body is the JSON Schema of the request body's properties, sent flat
	// as the SDK's own clients send it.
	Body map[string]any `json:"body,omitempty"`
	// Unscoped marks the few endpoints outside the account prefix.
	Unscoped bool `json:"unscoped,omitempty"`
}

// Domain is one gateway tool: a curated group of operations exposed as a
// single MCP tool with action dispatch.
type Domain struct {
	Key        string       // short name, e.g. "cards"
	Tool       string       // MCP tool name, e.g. "fizzy_cards"
	Title      string       // human-readable tool title, e.g. "Fizzy Cards"
	Blurb      string       // first line of the tool description
	Operations []*Operation // sorted by action name
}

var _ gateway.Domain = (*Domain)(nil)

// Name returns the short domain key, e.g. "cards".
func (d *Domain) Name() string { return d.Key }

// ToolName returns the MCP tool name, e.g. "fizzy_cards".
func (d *Domain) ToolName() string { return d.Tool }

// ToolTitle returns the human-readable tool title, e.g. "Fizzy Cards".
func (d *Domain) ToolTitle() string { return d.Title }

// Find returns the dispatch surface of the operation registered under the
// given action name.
func (d *Domain) Find(action string) (gateway.Operation, bool) {
	op, ok := d.Operation(action)
	if !ok {
		return gateway.Operation{}, false
	}
	return gateway.Operation{Action: op.Action, ReadOnly: op.ReadOnly}, true
}

// FilterReadOnly returns a copy of the domain containing only read-only
// operations, reporting false when none remain.
func (d *Domain) FilterReadOnly() (gateway.Domain, bool) {
	filtered := &Domain{Key: d.Key, Tool: d.Tool, Title: d.Title, Blurb: d.Blurb}
	for _, op := range d.Operations {
		if op.ReadOnly {
			filtered.Operations = append(filtered.Operations, op)
		}
	}
	if len(filtered.Operations) == 0 {
		return nil, false
	}
	return filtered, true
}

// Operation returns the operation registered under the given action name.
func (d *Domain) Operation(action string) (*Operation, bool) {
	for _, op := range d.Operations {
		if op.Action == action {
			return op, true
		}
	}
	return nil, false
}

// AllReadOnly reports whether every operation in the domain is read-only.
func (d *Domain) AllReadOnly() bool {
	for _, op := range d.Operations {
		if !op.ReadOnly {
			return false
		}
	}
	return true
}

// AllIdempotent reports whether repeating any call is safe: every write
// operation is idempotent. Read operations count as idempotent regardless,
// so an all-read domain is vacuously idempotent.
func (d *Domain) AllIdempotent() bool {
	for _, op := range d.Operations {
		if !op.ReadOnly && !op.Idempotent {
			return false
		}
	}
	return true
}

// AnyDestructive reports whether any operation deletes or irreversibly
// alters data.
func (d *Domain) AnyDestructive() bool {
	for _, op := range d.Operations {
		if op.Destructive {
			return true
		}
	}
	return false
}

// Description renders the tool description: the domain blurb, the gateway
// calling convention, and a one-line summary per action. Matches the
// toolkit catalog's generated rendering, with an open-world note where an
// action reaches outside Fizzy.
func (d *Domain) Description() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n\n", d.Blurb)
	b.WriteString("Gateway tool: call with {\"action\": \"...\", \"params\": {...}}.\n")
	fmt.Fprintf(&b, "Call {\"action\": %q, \"params\": {\"action\": \"NAME\"}} for an action's full parameter schema.\n\n", gateway.DescribeAction)
	b.WriteString("ACTIONS (RO = read-only):\n")
	for _, op := range d.Operations {
		var notes []string
		if op.ReadOnly {
			notes = append(notes, "RO")
		}
		if op.Destructive {
			notes = append(notes, "destructive")
		}
		if op.OpenWorld {
			notes = append(notes, "open-world")
		}
		if op.Paginated {
			notes = append(notes, "paginated")
		}
		suffix := ""
		if len(notes) > 0 {
			suffix = " (" + strings.Join(notes, ", ") + ")"
		}
		fmt.Fprintf(&b, "- %s%s: %s\n", op.Action, suffix, op.Summary)
	}
	return b.String()
}

// InputSchema renders the JSON Schema for the gateway tool's arguments.
// Per-action parameter and body schemas are served on demand via the
// describe action rather than inlined here, keeping tools/list small.
func (d *Domain) InputSchema() map[string]any {
	actions := make([]any, 0, len(d.Operations)+1)
	for _, op := range d.Operations {
		actions = append(actions, op.Action)
	}
	actions = append(actions, gateway.DescribeAction)
	return map[string]any{
		"type":                 "object",
		"required":             []any{"action"},
		"additionalProperties": false,
		"properties": map[string]any{
			"action": map[string]any{
				"type": "string",
				"enum": actions,
			},
			"params": map[string]any{
				"type":        "object",
				"description": "Parameters for the action. Call describe for the action's schema.",
			},
		},
	}
}

// Describe returns the describe payload for one action, or for the whole
// domain when action is empty.
func (d *Domain) Describe(action string) (any, error) {
	if action == "" {
		summaries := make([]map[string]any, 0, len(d.Operations))
		for _, op := range d.Operations {
			summaries = append(summaries, map[string]any{
				"action":      op.Action,
				"summary":     op.Summary,
				"readonly":    op.ReadOnly,
				"destructive": op.Destructive,
				"open_world":  op.OpenWorld,
			})
		}
		return map[string]any{"domain": d.Key, "actions": summaries}, nil
	}
	op, ok := d.Operation(action)
	if !ok {
		return nil, fmt.Errorf("unknown action %q in domain %q (actions: %s)", action, d.Key, strings.Join(d.ActionNames(), ", "))
	}
	return op, nil
}

// ActionNames returns the domain's action names in sorted order.
func (d *Domain) ActionNames() []string {
	names := make([]string, 0, len(d.Operations))
	for _, op := range d.Operations {
		names = append(names, op.Action)
	}
	sort.Strings(names)
	return names
}

var (
	loaded     []*Domain
	loadOnce   sync.Once
	errLoading error
)

// Load builds the served domains from the SDK's embedded catalog and the
// overlay in domains.go, validates them, and returns them ready for the
// gateway. A curation mistake, or an SDK bump that drops or reshapes a
// served operation, fails here, at startup, not at dispatch time. The
// result is built once and shared; treat it as read-only.
func Load() ([]*Domain, error) {
	loadOnce.Do(func() {
		loaded, errLoading = build(specs)
	})
	return loaded, errLoading
}

// GatewayDomains adapts the catalog for gateway.New.
func GatewayDomains(domains []*Domain) []gateway.Domain {
	out := make([]gateway.Domain, len(domains))
	for i, d := range domains {
		out[i] = d
	}
	return out
}

func validate(d *Domain) error {
	if strings.TrimSpace(d.Title) == "" {
		return fmt.Errorf("no title (connector directories require a title on every tool)")
	}
	seen := map[string]bool{gateway.DescribeAction: true}
	sorted := sort.SliceIsSorted(d.Operations, func(i, j int) bool {
		return d.Operations[i].Action < d.Operations[j].Action
	})
	if !sorted {
		return fmt.Errorf("operations must be sorted by action name")
	}
	for _, op := range d.Operations {
		if seen[op.Action] {
			return fmt.Errorf("duplicate or reserved action %q", op.Action)
		}
		seen[op.Action] = true
		if strings.TrimSpace(op.Summary) == "" {
			return fmt.Errorf("action %q: no summary", op.Action)
		}
		if op.ReadOnly != (op.Method == "GET") {
			return fmt.Errorf("action %q: readonly must mirror the method (GET and only GET reads)", op.Action)
		}
		if op.ReadOnly && !op.Idempotent {
			return fmt.Errorf("action %q: read-only actions are idempotent by nature", op.Action)
		}
		if op.ReadOnly && (op.Destructive || op.OpenWorld) {
			// Contradictory annotations resolve differently across MCP
			// clients; refuse the shape rather than emit it.
			return fmt.Errorf("action %q: declared both readonly and destructive or open-world", op.Action)
		}
		if err := validateParams(op); err != nil {
			return fmt.Errorf("action %q: %w", op.Action, err)
		}
	}
	return nil
}

func validateParams(op *Operation) error {
	pathParams := map[string]bool{}
	names := map[string]bool{}
	for _, p := range op.Params {
		if names[p.Name] {
			return fmt.Errorf("param %q declared twice", p.Name)
		}
		names[p.Name] = true
		switch p.In {
		case "path":
			if !p.Required {
				return fmt.Errorf("path param %q must be required", p.Name)
			}
			pathParams[p.Name] = true
		case "query":
		default:
			return fmt.Errorf("param %q: in must be \"path\" or \"query\", got %q", p.Name, p.In)
		}
		if p.Schema == nil {
			return fmt.Errorf("param %q has no schema", p.Name)
		}
	}
	for _, token := range PathTokens(op.Path) {
		if !pathParams[token] {
			return fmt.Errorf("path token {%s} has no matching path param", token)
		}
		delete(pathParams, token)
	}
	for name := range pathParams {
		return fmt.Errorf("path param %q does not appear in path %q", name, op.Path)
	}
	if op.Body != nil {
		if op.Body["type"] != "object" {
			return fmt.Errorf("body schema must be an object schema")
		}
		props, _ := op.Body["properties"].(map[string]any)
		for name := range props {
			if names[name] {
				return fmt.Errorf("body field %q shadows a path or query param", name)
			}
		}
	}
	return nil
}

// PathTokens returns the {name} tokens in a path template, in order.
func PathTokens(path string) []string {
	var tokens []string
	rest := path
	for {
		i := strings.IndexByte(rest, '{')
		if i < 0 {
			return tokens
		}
		rest = rest[i+1:]
		j := strings.IndexByte(rest, '}')
		if j < 0 {
			return tokens
		}
		tokens = append(tokens, rest[:j])
		rest = rest[j+1:]
	}
}
