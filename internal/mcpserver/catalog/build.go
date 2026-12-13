package catalog

import (
	"fmt"
	"sort"
	"strings"
	"unicode"

	sdkcatalog "github.com/basecamp/fizzy-sdk/go/pkg/fizzy/catalog"
)

// accountPrefix starts every account-scoped path in the SDK catalog. The
// dispatcher's account client supplies the account itself.
const accountPrefix = "/{accountId}"

// defaultPageParam is the page query parameter when the catalog names none.
const defaultPageParam = "page"

// domainSpec is one served domain: an SDK tag, and the operations under it
// the CLI serves.
type domainSpec struct {
	Key     string // short name, e.g. "cards"; the tool is "fizzy_" + Key
	Tag     string // the SDK catalog tag its operations carry
	Title   string
	Blurb   string
	Actions []actionSpec
}

// actionSpec serves one SDK operation as one action.
type actionSpec struct {
	ID      string // SDK operationId, e.g. "CreateCard"
	Action  string // wire action name, e.g. "create_card"
	Summary string // only where the operation's spec has no description
	Tag     string // only where the operation's tag differs from its domain's
}

// build joins the overlay to the SDK's embedded catalog.
func build(specs []domainSpec) ([]*Domain, error) {
	c, err := sdkcatalog.Load()
	if err != nil {
		return nil, err
	}
	return buildFrom(c, specs, pagedBeyondSpec)
}

func buildFrom(c *sdkcatalog.Catalog, specs []domainSpec, paged map[string]string) ([]*Domain, error) {
	served := map[string]string{}
	keys := map[string]bool{}
	domains := make([]*Domain, 0, len(specs))
	for _, spec := range specs {
		if keys[spec.Key] {
			return nil, fmt.Errorf("duplicate domain key %q", spec.Key)
		}
		keys[spec.Key] = true
		d := &Domain{Key: spec.Key, Tool: "fizzy_" + spec.Key, Title: spec.Title, Blurb: spec.Blurb}
		for _, a := range spec.Actions {
			if where, dup := served[a.ID]; dup {
				return nil, fmt.Errorf("operation %s served twice (%s and %s/%s)", a.ID, where, spec.Key, a.Action)
			}
			served[a.ID] = spec.Key + "/" + a.Action
			sop, ok := c.Operation(a.ID)
			if !ok {
				return nil, fmt.Errorf("domain %q: action %q serves %s, which the SDK catalog no longer has", spec.Key, a.Action, a.ID)
			}
			wantTag := spec.Tag
			if a.Tag != "" {
				wantTag = a.Tag
			}
			if sop.Tag != wantTag {
				return nil, fmt.Errorf("domain %q: %s is tagged %q, not %q", spec.Key, a.ID, sop.Tag, wantTag)
			}
			op, err := convert(sop, a, paged[a.ID])
			if err != nil {
				return nil, fmt.Errorf("domain %q: action %q (%s): %w", spec.Key, a.Action, a.ID, err)
			}
			d.Operations = append(d.Operations, op)
		}
		sort.Slice(d.Operations, func(i, j int) bool { return d.Operations[i].Action < d.Operations[j].Action })
		if err := validate(d); err != nil {
			return nil, fmt.Errorf("domain %q: %w", d.Key, err)
		}
		domains = append(domains, d)
	}
	for id := range paged {
		if _, ok := served[id]; !ok {
			return nil, fmt.Errorf("pagination overlay for %s, which no domain serves", id)
		}
	}
	return domains, nil
}

// convert derives one served action from its SDK operation:
//   - Unscoped when the path lacks the account prefix; otherwise the prefix
//     and its accountId param go, since the account client supplies them.
//   - Path params in snake_case (cardNumber → card_number), the path's
//     tokens renamed to match, so callers keep the names they had.
//   - Rails array query params without their [] suffix (board_ids[] →
//     board_ids); the dispatcher adds it back when it encodes an array.
//   - Paginated from the catalog's pagination policy, or the overlay where
//     the spec lacks one, with its page param.
//   - Traits as the model declares them; reads count as idempotent.
//   - The summary from the description's first sentence, or the overlay.
func convert(sop *sdkcatalog.Operation, a actionSpec, pagedReason string) (*Operation, error) {
	if sop.BodyMediaType != "" {
		return nil, fmt.Errorf("body is %s; the dispatcher sends only JSON", sop.BodyMediaType)
	}

	path, scoped := strings.CutPrefix(sop.Path, accountPrefix)
	if scoped && !strings.HasPrefix(path, "/") {
		return nil, fmt.Errorf("path %q has no segment after the account", sop.Path)
	}

	op := &Operation{
		Action:           a.Action,
		OperationID:      sop.ID,
		Method:           sop.Method,
		Doc:              sop.Doc,
		ReadOnly:         sop.ReadOnly,
		Idempotent:       sop.ReadOnly || sop.Idempotent,
		Destructive:      sop.IsDestructive(),
		OpenWorld:        sop.IsOpenWorld(),
		UntrustedContent: sop.HasUntrustedContent(),
		Body:             sop.Body,
		Unscoped:         !scoped,
	}

	for _, p := range sop.Params {
		switch p.In {
		case "path":
			if scoped && p.Name == "accountId" {
				continue
			}
			name := snakeCase(p.Name)
			path = strings.ReplaceAll(path, "{"+p.Name+"}", "{"+name+"}")
			op.Params = append(op.Params, Param{Name: name, In: "path", Required: p.Required, Description: p.Description, Schema: p.Schema})
		case "query":
			name, array := strings.CutSuffix(p.Name, "[]")
			if array && p.Schema["type"] != "array" {
				return nil, fmt.Errorf("query param %q has a [] name but a %v schema", p.Name, p.Schema["type"])
			}
			op.Params = append(op.Params, Param{Name: name, In: "query", Required: p.Required, Description: p.Description, Schema: p.Schema})
		default:
			return nil, fmt.Errorf("param %q is in %q; the dispatcher places only path and query params", p.Name, p.In)
		}
	}
	op.Path = path

	switch {
	case pagedReason != "" && sop.Paginated():
		return nil, fmt.Errorf("the SDK now declares its pagination; drop the pagedBeyondSpec entry")
	case pagedReason != "" || sop.Paginated():
		op.Paginated = true
		name := defaultPageParam
		if sop.Pagination != nil && sop.Pagination.PageParam != "" {
			name = sop.Pagination.PageParam
		}
		if !hasParam(op.Params, name) {
			op.Params = append(op.Params, Param{
				Name: name, In: "query",
				Description: "Page number; responses include next_page when more results exist.",
				Schema:      map[string]any{"type": "integer", "description": "Page number"},
			})
		}
	}

	switch {
	case sop.Doc != "" && a.Summary != "":
		return nil, fmt.Errorf("the spec describes this operation; drop the overlay summary and let its first sentence stand")
	case sop.Doc != "":
		op.Summary = firstSentence(sop.Doc)
	default:
		op.Summary = a.Summary
	}

	return op, nil
}

func hasParam(params []Param, name string) bool {
	for _, p := range params {
		if p.Name == name {
			return true
		}
	}
	return false
}

// snakeCase spells a lowerCamelCase identifier in snake_case:
// "cardNumber" → "card_number". Already-snake names pass through.
func snakeCase(s string) string {
	var b strings.Builder
	for i, r := range s {
		if unicode.IsUpper(r) {
			if i > 0 {
				b.WriteByte('_')
			}
			r = unicode.ToLower(r)
		}
		b.WriteRune(r)
	}
	return b.String()
}

// firstSentence returns a description's first sentence, on one line: up to
// and including the first period that ends the text or is followed by
// whitespace.
func firstSentence(doc string) string {
	doc = strings.Join(strings.Fields(doc), " ")
	for i := 0; i < len(doc); i++ {
		if doc[i] == '.' && (i+1 == len(doc) || doc[i+1] == ' ') {
			return doc[:i+1]
		}
	}
	return doc
}
