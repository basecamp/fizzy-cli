// These tests pin the catalog the CLI serves: the overlay joins the SDK
// catalog cleanly, each derivation does what build.go says, and the full
// rendered surface is snapshotted so any change — including an SDK bump —
// shows its effect as a reviewable diff. The generic gateway machinery is
// covered by the toolkit's own suite in github.com/basecamp/mcp/gateway.
package catalog

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	sdkcatalog "github.com/basecamp/fizzy-sdk/go/pkg/fizzy/catalog"
	"github.com/basecamp/mcp/mcptest"
)

func load(t *testing.T) []*Domain {
	t.Helper()
	domains, err := Load()
	if err != nil {
		t.Fatalf("catalog must build cleanly: %v", err)
	}
	return domains
}

func sdkOperation(t *testing.T, id string) *sdkcatalog.Operation {
	t.Helper()
	c, err := sdkcatalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	op, ok := c.Operation(id)
	if !ok {
		t.Fatalf("SDK catalog has no %s", id)
	}
	return op
}

func TestCatalogShape(t *testing.T) {
	domains := load(t)

	keys := make([]string, 0, len(domains))
	total := 0
	for _, d := range domains {
		keys = append(keys, d.Key)
		total += len(d.Operations)
		if d.Tool != "fizzy_"+d.Key {
			t.Errorf("domain %q tool = %q", d.Key, d.Tool)
		}
		if d.Blurb == "" {
			t.Errorf("domain %q has no blurb", d.Key)
		}
	}
	want := []string{"identity", "boards", "columns", "cards", "comments", "steps", "tags", "users"}
	if got, expected := strings.Join(keys, ","), strings.Join(want, ","); got != expected {
		t.Errorf("domains = %s, want %s", got, expected)
	}
	if total != 45 {
		t.Errorf("operations = %d, want 45 (the count is deliberate; update alongside the snapshot)", total)
	}
}

func TestOnlyIdentityIsUnscoped(t *testing.T) {
	for _, d := range load(t) {
		for _, op := range d.Operations {
			if op.Unscoped && op.Action != "get_identity" {
				t.Errorf("%s/%s is unscoped; unscoped operations are the deliberate exception", d.Key, op.Action)
			}
		}
	}
}

// TestServedActionsFollowTheSDK holds every served action to the SDK
// operation it names: method, path and traits are the catalog's, never a
// local judgment.
func TestServedActionsFollowTheSDK(t *testing.T) {
	for _, d := range load(t) {
		for _, op := range d.Operations {
			sop := sdkOperation(t, op.OperationID)
			key := d.Key + "/" + op.Action
			if op.Method != sop.Method {
				t.Errorf("%s: method %s, SDK %s", key, op.Method, sop.Method)
			}
			wantPath := sop.Path
			if !op.Unscoped {
				wantPath = strings.TrimPrefix(wantPath, accountPrefix)
			}
			for _, p := range sop.Params {
				if p.In == "path" {
					wantPath = strings.ReplaceAll(wantPath, "{"+p.Name+"}", "{"+snakeCase(p.Name)+"}")
				}
			}
			if op.Path != wantPath {
				t.Errorf("%s: path %s, want %s", key, op.Path, wantPath)
			}
			if op.Unscoped == strings.HasPrefix(sop.Path, accountPrefix+"/") {
				t.Errorf("%s: unscoped = %v for SDK path %s", key, op.Unscoped, sop.Path)
			}
			if op.ReadOnly != sop.ReadOnly || op.Destructive != sop.IsDestructive() ||
				op.OpenWorld != sop.IsOpenWorld() || op.UntrustedContent != sop.HasUntrustedContent() {
				t.Errorf("%s: traits (ro %v, destructive %v, open-world %v, untrusted %v) drift from the SDK's", key, op.ReadOnly, op.Destructive, op.OpenWorld, op.UntrustedContent)
			}
			if op.Idempotent != (sop.ReadOnly || sop.Idempotent) {
				t.Errorf("%s: idempotent = %v", key, op.Idempotent)
			}
			if _, overlaid := pagedBeyondSpec[sop.ID]; op.Paginated != (sop.Paginated() || overlaid) {
				t.Errorf("%s: paginated = %v", key, op.Paginated)
			}
		}
	}
}

func TestPaginatedOperationsTakePage(t *testing.T) {
	for _, d := range load(t) {
		for _, op := range d.Operations {
			hasPage := false
			for _, p := range op.Params {
				if p.Name == "page" && p.In == "query" {
					hasPage = true
				}
			}
			if op.Paginated != hasPage {
				t.Errorf("%s/%s: paginated and the page param travel together", d.Key, op.Action)
			}
		}
	}
}

func TestNoParamLeaksTheAccountOrRailsArraySuffix(t *testing.T) {
	for _, d := range load(t) {
		for _, op := range d.Operations {
			for _, p := range op.Params {
				if p.Name == "accountId" || p.Name == "account_id" || strings.HasSuffix(p.Name, "[]") || p.Name != snakeCase(p.Name) {
					t.Errorf("%s/%s: param %q", d.Key, op.Action, p.Name)
				}
			}
		}
	}
}

func TestBodyRequiredFieldsExist(t *testing.T) {
	for _, d := range load(t) {
		for _, op := range d.Operations {
			if op.Body == nil {
				continue
			}
			props, ok := op.Body["properties"].(map[string]any)
			if !ok {
				t.Errorf("%s/%s: body must declare properties", d.Key, op.Action)
				continue
			}
			if required, ok := op.Body["required"].([]any); ok {
				for _, name := range required {
					field, _ := name.(string)
					if _, present := props[field]; !present {
						t.Errorf("%s/%s: required field %q must be a property", d.Key, op.Action, field)
					}
				}
			}
		}
	}
}

func boolPtr(b bool) *bool { return &b }

func TestConvertDerivations(t *testing.T) {
	sop := &sdkcatalog.Operation{
		ID: "ListThings", Tag: "Things", Method: "GET",
		Path:             "/{accountId}/boards/{boardId}/things.json",
		ReadOnly:         true,
		Destructive:      boolPtr(false),
		OpenWorld:        boolPtr(false),
		UntrustedContent: boolPtr(true),
		Pagination:       &sdkcatalog.Pagination{Style: "link", PageParam: "page"},
		Params: []sdkcatalog.Param{
			{Name: "accountId", In: "path", Required: true, Schema: map[string]any{"type": "string"}},
			{Name: "boardId", In: "path", Required: true, Schema: map[string]any{"type": "string"}},
			{Name: "tag_ids[]", In: "query", Schema: map[string]any{"type": "array", "items": map[string]any{"type": "string"}}},
		},
	}
	op, err := convert(sop, actionSpec{ID: "ListThings", Action: "list_things", Summary: "List things"}, "")
	if err != nil {
		t.Fatal(err)
	}
	if op.Path != "/boards/{board_id}/things.json" || op.Unscoped {
		t.Errorf("path = %q unscoped = %v", op.Path, op.Unscoped)
	}
	names := make([]string, 0, len(op.Params))
	for _, p := range op.Params {
		names = append(names, p.In+":"+p.Name)
	}
	if got := strings.Join(names, ","); got != "path:board_id,query:tag_ids,query:page" {
		t.Errorf("params = %s", got)
	}
	if !op.Idempotent || !op.Paginated || !op.UntrustedContent || op.Destructive || op.OpenWorld {
		t.Errorf("traits = %+v", op)
	}
	if op.Summary != "List things" {
		t.Errorf("summary = %q", op.Summary)
	}

	unscoped := &sdkcatalog.Operation{ID: "GetMe", Method: "GET", Path: "/my/identity.json", ReadOnly: true}
	op, err = convert(unscoped, actionSpec{Action: "get_me", Summary: "x"}, "")
	if err != nil {
		t.Fatal(err)
	}
	if !op.Unscoped || op.Path != "/my/identity.json" {
		t.Errorf("unscoped path = %q unscoped = %v", op.Path, op.Unscoped)
	}

	write := &sdkcatalog.Operation{
		ID: "UpdateThing", Method: "PATCH", Path: "/{accountId}/things/{thingId}",
		Doc:         "Updates a thing. Send at least one field.\nOr else.",
		Idempotent:  true,
		Destructive: boolPtr(true), OpenWorld: boolPtr(true),
		Params: []sdkcatalog.Param{{Name: "thingId", In: "path", Required: true, Schema: map[string]any{"type": "string"}}},
	}
	op, err = convert(write, actionSpec{Action: "update_thing"}, "")
	if err != nil {
		t.Fatal(err)
	}
	if op.Summary != "Updates a thing." || op.Doc != write.Doc {
		t.Errorf("summary = %q", op.Summary)
	}
	if !op.Idempotent || !op.Destructive || !op.OpenWorld || op.ReadOnly {
		t.Errorf("write traits = %+v", op)
	}

	unpaged := &sdkcatalog.Operation{ID: "ListOther", Method: "GET", Path: "/{accountId}/others.json", ReadOnly: true}
	op, err = convert(unpaged, actionSpec{Action: "list_others", Summary: "x"}, "the server pages it")
	if err != nil {
		t.Fatal(err)
	}
	if !op.Paginated || !hasParam(op.Params, "page") {
		t.Errorf("overlaid pagination: paginated = %v params = %+v", op.Paginated, op.Params)
	}
}

func TestConvertRefuses(t *testing.T) {
	base := func() *sdkcatalog.Operation {
		return &sdkcatalog.Operation{ID: "X", Method: "GET", Path: "/{accountId}/x.json", ReadOnly: true}
	}
	cases := []struct {
		name  string
		op    func() *sdkcatalog.Operation
		spec  actionSpec
		paged string
		want  string
	}{
		{"summary over a spec description", func() *sdkcatalog.Operation { o := base(); o.Doc = "Does x."; return o },
			actionSpec{Action: "x", Summary: "x"}, "", "drop the overlay summary"},
		{"pagination overlay the SDK no longer needs", func() *sdkcatalog.Operation {
			o := base()
			o.Pagination = &sdkcatalog.Pagination{Style: "link"}
			return o
		}, actionSpec{Action: "x", Summary: "x"}, "pages", "drop the pagedBeyondSpec entry"},
		{"[] name on a scalar", func() *sdkcatalog.Operation {
			o := base()
			o.Params = []sdkcatalog.Param{{Name: "ids[]", In: "query", Schema: map[string]any{"type": "string"}}}
			return o
		}, actionSpec{Action: "x", Summary: "x"}, "", "[] name"},
		{"non-JSON body", func() *sdkcatalog.Operation { o := base(); o.BodyMediaType = "application/octet-stream"; return o },
			actionSpec{Action: "x", Summary: "x"}, "", "only JSON"},
		{"header param", func() *sdkcatalog.Operation {
			o := base()
			o.Params = []sdkcatalog.Param{{Name: "X-Thing", In: "header", Schema: map[string]any{"type": "string"}}}
			return o
		}, actionSpec{Action: "x", Summary: "x"}, "", "only path and query"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := convert(tc.op(), tc.spec, tc.paged)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err = %v, want it to mention %q", err, tc.want)
			}
		})
	}
}

func TestBuildRefusesAnOverlayTheSDKDoesNotBack(t *testing.T) {
	c, err := sdkcatalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	spec := func(actions ...actionSpec) []domainSpec {
		return []domainSpec{{Key: "cards", Tag: "Cards", Title: "Fizzy Cards", Blurb: "b", Actions: actions}}
	}
	cases := []struct {
		name  string
		specs []domainSpec
		paged map[string]string
		want  string
	}{
		{"an operation the SDK dropped", spec(actionSpec{ID: "NoSuchOperation", Action: "x", Summary: "x"}), nil, "no longer has"},
		{"an operation under another tag", spec(actionSpec{ID: "GetBoard", Action: "x", Summary: "x"}), nil, "is tagged"},
		{"an operation served twice", spec(
			actionSpec{ID: "GetCard", Action: "a", Summary: "x"},
			actionSpec{ID: "GetCard", Action: "b", Summary: "x"},
		), nil, "served twice"},
		{"a missing summary", spec(actionSpec{ID: "GetCard", Action: "get_card"}), nil, "no summary"},
		{"a pagination overlay for nothing served", spec(actionSpec{ID: "GetCard", Action: "get_card", Summary: "x"}),
			map[string]string{"ListUsers": "x"}, "no domain serves"},
		{"duplicate domain keys", append(spec(actionSpec{ID: "GetCard", Action: "get_card", Summary: "x"}),
			spec(actionSpec{ID: "ListCards", Action: "list_cards", Summary: "x"})...), nil, "duplicate domain key"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := buildFrom(c, tc.specs, tc.paged)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err = %v, want it to mention %q", err, tc.want)
			}
		})
	}
}

func TestSnakeCase(t *testing.T) {
	for in, want := range map[string]string{"cardNumber": "card_number", "boardId": "board_id", "page": "page", "already_snake": "already_snake"} {
		if got := snakeCase(in); got != want {
			t.Errorf("snakeCase(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFirstSentence(t *testing.T) {
	for in, want := range map[string]string{
		"Updates a board. Send at least one.":          "Updates a board.",
		"Sends the card back to triage (Maybe?). Then": "Sends the card back to triage (Maybe?).",
		"Spans\nlines. Second.":                        "Spans lines.",
		"No period at all":                             "No period at all",
		"Version 1.2 ships. Next.":                     "Version 1.2 ships.",
	} {
		if got := firstSentence(in); got != want {
			t.Errorf("firstSentence(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestValidateRejectsCurationMistakes(t *testing.T) {
	str := map[string]any{"type": "string"}
	cases := []struct {
		name   string
		domain *Domain
		want   string
	}{
		{
			"unsorted operations",
			&Domain{Key: "x", Tool: "fizzy_x", Title: "X", Operations: []*Operation{
				{Action: "b", Summary: "s", Method: "GET", Path: "/b", ReadOnly: true, Idempotent: true},
				{Action: "a", Summary: "s", Method: "GET", Path: "/a", ReadOnly: true, Idempotent: true},
			}},
			"sorted",
		},
		{
			"reserved describe action",
			&Domain{Key: "x", Tool: "fizzy_x", Title: "X", Operations: []*Operation{
				{Action: "describe", Summary: "s", Method: "GET", Path: "/x", ReadOnly: true, Idempotent: true},
			}},
			"reserved",
		},
		{
			"write marked read-only",
			&Domain{Key: "x", Tool: "fizzy_x", Title: "X", Operations: []*Operation{
				{Action: "a", Summary: "s", Method: "POST", Path: "/a", ReadOnly: true, Idempotent: true},
			}},
			"readonly must mirror the method",
		},
		{
			"path token without param",
			&Domain{Key: "x", Tool: "fizzy_x", Title: "X", Operations: []*Operation{
				{Action: "a", Summary: "s", Method: "GET", Path: "/a/{id}", ReadOnly: true, Idempotent: true},
			}},
			"no matching path param",
		},
		{
			"path param not in path",
			&Domain{Key: "x", Tool: "fizzy_x", Title: "X", Operations: []*Operation{
				{Action: "a", Summary: "s", Method: "GET", Path: "/a", ReadOnly: true, Idempotent: true,
					Params: []Param{{Name: "id", In: "path", Required: true, Schema: str}}},
			}},
			"does not appear in path",
		},
		{
			"missing title",
			&Domain{Key: "x", Tool: "fizzy_x", Operations: []*Operation{
				{Action: "a", Summary: "s", Method: "GET", Path: "/a", ReadOnly: true, Idempotent: true},
			}},
			"no title",
		},
		{
			"read not marked idempotent",
			&Domain{Key: "x", Tool: "fizzy_x", Title: "X", Operations: []*Operation{
				{Action: "a", Summary: "s", Method: "GET", Path: "/a", ReadOnly: true},
			}},
			"idempotent by nature",
		},
		{
			"read marked destructive",
			&Domain{Key: "x", Tool: "fizzy_x", Title: "X", Operations: []*Operation{
				{Action: "a", Summary: "s", Method: "GET", Path: "/a", ReadOnly: true, Idempotent: true, Destructive: true},
			}},
			"both readonly and destructive",
		},
		{
			"read marked open-world",
			&Domain{Key: "x", Tool: "fizzy_x", Title: "X", Operations: []*Operation{
				{Action: "a", Summary: "s", Method: "GET", Path: "/a", ReadOnly: true, Idempotent: true, OpenWorld: true},
			}},
			"open-world",
		},
		{
			"body field shadowing a param",
			&Domain{Key: "x", Tool: "fizzy_x", Title: "X", Operations: []*Operation{
				{Action: "a", Summary: "s", Method: "POST", Path: "/a/{id}",
					Params: []Param{{Name: "id", In: "path", Required: true, Schema: str}},
					Body:   map[string]any{"type": "object", "properties": map[string]any{"id": str}}},
			}},
			"shadows",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validate(tc.domain)
			if err == nil {
				t.Fatal("validate accepted the mistake")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error = %q, want it to mention %q", err, tc.want)
			}
		})
	}
}

// TestSnapshot renders the entire served surface — tool names,
// descriptions, input schemas, and every action's describe payload — so a
// catalog change shows its full effect as a reviewable diff. Regenerate
// with `go test ./internal/mcpserver/catalog -update`.
func TestSnapshot(t *testing.T) {
	var b strings.Builder
	for _, d := range load(t) {
		b.WriteString("==== TOOL " + d.ToolName() + " ====\n")
		b.WriteString(d.Description())
		b.WriteString("---- input schema ----\n")
		writeJSON(t, &b, d.InputSchema())
		for _, op := range d.Operations {
			b.WriteString("---- describe " + op.Action + " ----\n")
			payload, err := d.Describe(op.Action)
			if err != nil {
				t.Fatal(err)
			}
			writeJSON(t, &b, payload)
		}
	}
	mcptest.Snapshot(t, filepath.Join("testdata", "catalog_snapshot.txt"), []byte(b.String()))
}

func writeJSON(t *testing.T, b *strings.Builder, v any) {
	t.Helper()
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	b.Write(data)
	b.WriteString("\n")
}
